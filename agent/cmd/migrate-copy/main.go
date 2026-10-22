// migrate-copy applies only database migrations to an explicitly marked copy.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/init/db"
	"github.com/1Panel-dev/1Panel/agent/init/migration"
	"github.com/1Panel-dev/1Panel/agent/utils/re"
	"github.com/1Panel-dev/1Panel/platform"
	"github.com/sirupsen/logrus"
)

func main() {
	if len(os.Args) != 2 {
		panic("usage: migrate-copy COPY_ROOT")
	}
	root, err := platform.PrepareMigrationCopy(os.Args[1])
	if err != nil {
		panic(err)
	}
	global.IsMaster = true
	global.CONF.Base.InstallDir = root
	global.CONF.Base.Mode = "stable"
	global.Dir.BaseDir = root
	global.Dir.DataDir = filepath.Join(root, "1panel")
	global.Dir.DbDir = filepath.Join(root, "1panel/db")
	global.Dir.LogDir = filepath.Join(root, "1panel/log")
	global.LOG = logrus.New()
	re.Init()
	db.Init()
	var count int64
	if err := global.DB.Table("migrations").Where("id = ?", "20240722-init-setting").Count(&count).Error; err != nil || count != 1 {
		panic("copy is not an initialized agent database")
	}
	migration.Init()
	if err := global.DB.Table("migrations").Count(&count).Error; err != nil {
		panic(err)
	}
	fmt.Printf("AGENT_MIGRATIONS_OK count=%d\n", count)
}
