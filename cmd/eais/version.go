package main

import "github.com/luannt2002/eais/internal/runtime"

var buildVersion string

func init() {
	runtime.SetBuildVersion(buildVersion)
}
