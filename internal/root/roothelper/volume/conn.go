package volume

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

const FD = 6

type request struct {
	Name     string `json:"name"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	Unmount  bool   `json:"unmount,omitempty"`
}

type reply struct {
	Error    string `json:"error,omitempty"`
	Detached bool   `json:"detached,omitempty"`
}

const fdSize = 4

const packetSize = 4096

func (r *Root) Serve(conn *os.File) error {
	fd := int(conn.Fd())
	buf := make([]byte, packetSize)
	for {
		n, _, _, _, err := unix.Recvmsg(fd, buf, nil, 0)
		if err != nil {
			return fmt.Errorf("a request of the volume: %w", err)
		}
		if n == 0 {
			return nil
		}
		rep, dev := r.answer(buf[:n])
		if err := sendReply(fd, rep, dev); err != nil {
			return err
		}
	}
}

func (r *Root) answer(data []byte) (reply, *os.File) {
	var req request
	var rep reply
	var dev *os.File
	err := json.Unmarshal(data, &req)
	switch {
	case err != nil:
		err = fmt.Errorf("a request of the volume: %w", err)
	case req.Unmount:
		rep.Detached, err = r.unmount(req.Name)
	default:
		dev, err = r.mount(req.Name, req.ReadOnly)
	}
	if err != nil {
		rep.Error = err.Error()
	}
	return rep, dev
}

func sendReply(fd int, rep reply, dev *os.File) error {
	data, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	var rights []byte
	if dev != nil {
		defer dev.Close()
		rights = unix.UnixRights(int(dev.Fd()))
	}
	if err := unix.Sendmsg(fd, data, rights, nil, 0); err != nil {
		return fmt.Errorf("an answer of the volume: %w", err)
	}
	return nil
}

type Client struct {
	mu   sync.Mutex
	conn *os.File
}

func NewClient(conn *os.File) *Client { return &Client{conn: conn} }

func (v *Client) Mount(name string, ro bool) (*os.File, error) {
	_, dev, err := v.ask(request{Name: name, ReadOnly: ro})
	return dev, err
}

func (v *Client) Unmount(name string) (bool, error) {
	rep, _, err := v.ask(request{Name: name, Unmount: true})
	return rep.Detached, err
}

func (v *Client) ask(req request) (reply, *os.File, error) {
	var rep reply
	data, err := json.Marshal(req)
	if err != nil {
		return rep, nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	fd := int(v.conn.Fd())
	if err := unix.Sendmsg(fd, data, nil, nil, 0); err != nil {
		return rep, nil, fmt.Errorf("ask the helper for the volume: %w", err)
	}
	buf, oob := make([]byte, packetSize), make([]byte, unix.CmsgSpace(fdSize))
	n, oobn, _, _, err := unix.Recvmsg(fd, buf, oob, unix.MSG_CMSG_CLOEXEC)
	if err != nil {
		return rep, nil, fmt.Errorf("the answer of the helper for the volume: %w", err)
	}
	if n == 0 {
		return rep, nil, errors.New("the helper closed the connection of the volume")
	}
	var dev *os.File
	if oobn > 0 {
		if dev, err = deviceOf(oob[:oobn]); err != nil {
			return rep, nil, err
		}
	}
	if err := json.Unmarshal(buf[:n], &rep); err != nil {
		err = errors.Join(fmt.Errorf("the answer of the helper for the volume: %w", err), closeDevice(dev))
		return rep, nil, err
	}
	if rep.Error != "" {
		return rep, nil, errors.Join(errors.New(rep.Error), closeDevice(dev))
	}
	return rep, dev, nil
}

func deviceOf(oob []byte) (*os.File, error) {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil || len(msgs) != 1 {
		return nil, fmt.Errorf("the device of FUSE from the helper: %d messages, %w", len(msgs), err)
	}
	fds, err := unix.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 {
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
		return nil, fmt.Errorf("the device of FUSE from the helper: %d descriptors, %w", len(fds), err)
	}
	return os.NewFile(uintptr(fds[0]), "/dev/fuse"), nil
}

func closeDevice(dev *os.File) error {
	if dev == nil {
		return nil
	}
	return dev.Close()
}
