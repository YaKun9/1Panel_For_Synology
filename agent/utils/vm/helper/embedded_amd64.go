//go:build amd64 && !synology

package helper

import _ "embed"

//go:embed bin/1panel-kvm-amd64
var embeddedHelper []byte

func embeddedHelperBytes() ([]byte, bool) {
	return embeddedHelper, len(embeddedHelper) > 0
}
