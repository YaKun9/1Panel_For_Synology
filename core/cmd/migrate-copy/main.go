// migrate-copy applies only database migrations to an explicitly marked copy.
// It never starts the HTTP server, cron jobs or business synchronization.
package main

import (
	"fmt"
	"os"

	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/init/db"
	"github.com/1Panel-dev/1Panel/core/init/migration"
	"github.com/1Panel-dev/1Panel/core/utils/re"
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
	global.CONF.Base.InstallDir = root
	global.CONF.Base.Mode = "stable"
	global.CONF.Base.Language = "en"
	global.LOG = logrus.New()
	re.Init()
	db.Init()
	var count int64
	if err := global.DB.Table("migrations").Where("id = ?", "20200908-add-table-setting").Count(&count).Error; err != nil || count != 1 {
		panic("copy is not an initialized core database")
	}
	migration.Init()
	if err := global.DB.Table("migrations").Count(&count).Error; err != nil {
		panic(err)
	}
	fmt.Printf("CORE_MIGRATIONS_OK count=%d\n", count)
}
