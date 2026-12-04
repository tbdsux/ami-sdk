module github.com/tbdsux/ami-sdk/router-clients/go

go 1.23

// v0.0.0 until the first release: the client needs an SDK version that has this go.mod, or Go finds
// amirouter in both modules. Users ignore the replace, so set a real SDK version before tagging.
require github.com/tbdsux/ami-sdk v0.0.0

replace github.com/tbdsux/ami-sdk => ../..
