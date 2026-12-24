package installer

// Shared command tokens: the scaffold proof, CLI dispatch and tests all name
// the same evolution commands and flags.
const (
	verbAdvise           = "advise"
	verbMigrate          = "migrate"
	verbDoctor           = "doctor"
	verbShape            = "shape"
	verbProfile          = "profile"
	verbHelp             = "help"
	verbVerify           = "verify"
	verbCheckUpdate      = "check-update"
	verbCheck            = "check"
	verbList             = "list"
	verbLocales          = "locales"
	verbBuild            = "build"
	helpIndexKey         = "index"
	helpTopicNewFeature  = "new feature"
	helpTopicShapeCheck  = "shape check"
	helpTopicRecipeCheck = "recipe check"
	evolutionCLIPath     = "./cmd/gogogo"
	dirFlag              = "-dir"
	makeCommand          = "make"
	countOnceFlag        = "-count=1"
	generateCommand      = "generate"
	targetExisting       = "existing"
	testVerb             = "test"
)
