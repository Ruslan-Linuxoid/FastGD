package config

import (
	"fmt"
	"strconv"

	"github.com/BurntSushi/toml"
)

func WithOwner(text string, uid, gid uint32, mountIn string) (string, error) {
	var f file
	md, err := toml.Decode(text, &f)
	if err != nil {
		return "", fmt.Errorf("in the config, %w", err)
	}
	head := fmt.Sprintf("# The owner of the files the mount shows, who signed in.\nuid = %d\ngid = %d\n", uid, gid)
	if !md.IsDefined("mount_in") {
		head += "# The folder the mount is in, in the home of the owner.\nmount_in = " + strconv.Quote(mountIn) + "\n"
	}
	text = head + "\n" + text
	if _, err := Parse(text); err != nil {
		return "", err
	}
	return text, nil
}
