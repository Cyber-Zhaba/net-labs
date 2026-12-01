package upload

import (
	"os"
	"time"

	"github.com/jlaffaye/ftp"
)

const (
	server   = "students.yss.su:21"
	user     = "ftpiu8"
	password = "3Ru7yOTA"
	dir      = "/Buldakov"
)

func File(path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	c, err := ftp.Dial(server, ftp.DialWithTimeout(10*time.Second), ftp.DialWithDisabledEPSV(true))
	if err != nil {
		return err
	}
	defer func() { _ = c.Quit() }()

	if err := c.Login(user, password); err != nil {
		return err
	}
	if err := c.ChangeDir(dir); err != nil {
		return err
	}
	return c.Stor(name, f)
}
