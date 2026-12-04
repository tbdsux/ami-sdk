module github.com/tbdsux/ami-sdk/router-clients/go

go 1.23

// Users get this SDK version and ignore the replace, which builds against this checkout. It must
// be a version that has this go.mod, or Go finds amirouter in both modules.
require github.com/tbdsux/ami-sdk v0.1.0

replace github.com/tbdsux/ami-sdk => ../..
