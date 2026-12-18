package driveapi

type cost struct {
	units  int
	write  bool
	upload bool
}

var (
	costDownload   = cost{units: 200}
	costList       = cost{units: 100}
	costWrite      = cost{units: 50, write: true}
	costOther      = cost{units: 5}
	costOtherWrite = cost{units: 5, write: true}

	costUpload = cost{units: 50, write: true, upload: true}
	costChunk  = cost{units: 5, write: true, upload: true}
)
