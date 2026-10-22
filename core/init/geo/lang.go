package geo

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/cmd"
	fileUtils "github.com/1Panel-dev/1Panel/core/utils/files"
	"github.com/1Panel-dev/1Panel/platform"
)

func Init() {
	go initLang()
}

func initLang() {
	geoPath := path.Join(global.CONF.Base.InstallDir, "1panel/geo/GeoIP.mmdb")
	isLangExist := fileUtils.Stat(path.Join(platform.LanguageDir(), "zh.sh"))
	isGeoExist := fileUtils.Stat(geoPath)
	if isLangExist && isGeoExist {
		return
	}
	upgradePath := path.Join(global.CONF.Base.InstallDir, "1panel/tmp/upgrade")
	tmpPath, err := loadRestorePath(upgradePath)
	upgradeDir := path.Join(upgradePath, tmpPath, "downloads")
	if err != nil || len(tmpPath) == 0 || !fileUtils.Stat(upgradeDir) {
		if !isLangExist {
			downloadLangFromRemote()
		}
		if !isGeoExist {
			downloadGeoFromRemote(geoPath)
		}
		return
	}

	files, _ := os.ReadDir(upgradeDir)
	if len(files) == 0 {
		tmpPath = "no such file"
	} else {
		for _, item := range files {
			if item.IsDir() && strings.HasPrefix(item.Name(), "1panel-") {
				tmpPath = path.Join(upgradePath, tmpPath, "downloads", item.Name())
				break
			}
		}
	}
	if tmpPath == "no such file" || !fileUtils.Stat(tmpPath) {
		if !isLangExist {
			downloadLangFromRemote()
		}
		if !isGeoExist {
			downloadGeoFromRemote(geoPath)
		}
		return
	}
	if !isLangExist {
		if !fileUtils.Stat(path.Join(tmpPath, "lang")) {
			downloadLangFromRemote()
			return
		}
		if err := cmd.NewCommandMgr().Run("cp", "-r", path.Join(tmpPath, "lang"), path.Dir(platform.LanguageDir())); err != nil {
			global.LOG.Errorf("load lang from package failed, %v", err)
			return
		}
		global.LOG.Info("init lang successful")
	}
	if !isGeoExist {
		if !fileUtils.Stat(path.Join(tmpPath, "GeoIP.mmdb")) {
			downloadGeoFromRemote(geoPath)
			return
		}
		if err := os.MkdirAll(path.Dir(geoPath), os.ModePerm); err != nil {
			global.LOG.Errorf("mkdir geo ip dir failed, %v", err)
			return
		}
		if err := cmd.NewCommandMgr().Run("cp", path.Join(tmpPath, "GeoIP.mmdb"), path.Dir(geoPath)+"/"); err != nil {
			global.LOG.Errorf("load geo ip from package failed, %v", err)
			return
		}
		global.LOG.Info("init geo ip successful")
	}
}

func loadRestorePath(upgradeDir string) (string, error) {
	if _, err := os.Stat(upgradeDir); err != nil && os.IsNotExist(err) {
		return "no such file", nil
	}
	files, err := os.ReadDir(upgradeDir)
	if err != nil {
		return "", err
	}
	var folders []string
	for _, file := range files {
		if file.IsDir() {
			folders = append(folders, file.Name())
		}
	}
	if len(folders) == 0 {
		return "no such file", nil
	}
	sort.Slice(folders, func(i, j int) bool {
		return folders[i] > folders[j]
	})
	return folders[0], nil
}

func downloadLangFromRemote() {
	base := path.Join(global.CONF.Base.InstallDir, "1panel/tmp")
	if err := os.MkdirAll(base, 0750); err != nil {
		global.LOG.Errorf("prepare language download: %v", err)
		return
	}
	tmp, err := os.MkdirTemp(base, "lang-")
	if err != nil {
		global.LOG.Errorf("prepare language download: %v", err)
		return
	}
	defer os.RemoveAll(tmp)
	archive := path.Join(tmp, "lang.tar.gz")
	url := fmt.Sprintf("%s/language/lang.tar.gz", global.ResourceURL())
	if err := fileUtils.DownloadFile(url, archive); err != nil {
		global.LOG.Errorf("download language files: %v", err)
		return
	}
	if err := os.MkdirAll(path.Dir(platform.LanguageDir()), 0755); err != nil {
		global.LOG.Errorf("prepare language directory: %v", err)
		return
	}
	if err := cmd.NewCommandMgr().Run("tar", "zxvfC", archive, path.Dir(platform.LanguageDir())); err != nil {
		global.LOG.Errorf("extract language files: %v", err)
		return
	}
	global.LOG.Info("download lang successful")
}

func downloadGeoFromRemote(targetPath string) {
	_ = os.MkdirAll(path.Dir(targetPath), os.ModePerm)
	pathItem := fmt.Sprintf("%s/geo/GeoIP.mmdb", global.ResourceURL())
	if err := fileUtils.DownloadFile(pathItem, targetPath); err != nil {
		global.LOG.Errorf("download geo ip failed, err: %v", err)
		return
	}
	global.LOG.Info("download geo ip successful")
}
