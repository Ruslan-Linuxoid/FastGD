package wallclock

var Waits = map[string]string{
	"internal/content/contentcache TestDirtyOverWaitsForTheCountUnderWay": "in a bubble it hangs: the count waits on a " +
		"sync.Mutex of the limit, which is no durable block",
	"internal/content/localedits TestAFileLockedForLongHoldsNoOtherFile": "its open of the locked file waits on a " +
		"mutex, which a bubble does not count as waiting, so the bubble's time never comes to its sleep",
	"internal/sync/upload TestAnUploadCalledOffInTheMiddleOfAChunkGoesOnAfterRestart": "it stops an upload in the " +
		"middle of a chunk by calling the request off, which the transport of a bubble does not cut",
	"internal/sync/upload TestFileIsWrittenAndReadWhileItTakesItsFileID": "in a bubble it hangs: busyWriter writes and " +
		"reads with no durable block, so the time of the bubble stands and the sleep of waitWrites does not end",
	"internal/content/localedits Within": "TestAFileLockedForLongHoldsNoOtherFile guards its calls " +
		"with it outside a bubble",
	"internal/drive/driveapi changedRights": "it asks a real Drive account over https",
	"internal/drive/driveemulator TestALateAnswerToARequestThatLeftHoldsNoClose": "its request goes to the server of " +
		"the emulator on a real port",
	"internal/drive/linkspeed TestTraceMeasuresTheWaitForTheAnswer": "it measures an answer of a server on a real port",
	"internal/content/localedits TestChangeOfAStateBeingForgottenIsKept": "in a bubble it hangs: the change waits on a " +
		"sync.Mutex of the keeper, which is no durable block",
	"internal/folders/mountcommands TestAClosedCommandCallsItsRequestOff": "it dials a unix socket of the system",
	"internal/folders/mountcommands TestAStopDoesNotWaitForARequestThatHasNotCome": "its connection is a unix " +
		"socket of the system, whose read the stop cuts",
	"internal/folders/mountcommands TestStopWithTheUploadsTakenReachesTheDrain": "the sync comes over a unix socket and " +
		"the uploads to a server on a real port",
	"internal/folders/mountcommands fakeBinder.change": "the change is driven over a unix socket of the system",
	"internal/folders/mountcommands fakeSync.SyncNow":  "the sync is answered over a unix socket of the system",
	"internal/folders/mountcommands waitFourUploads":   "the uploads come to a server on a real port",
	"internal/root/roothelper TestAPipeAtTheCopyHoldsNothingBack": "it makes and renames files on the disk beside a " +
		"pipe of the kernel",
	"internal/root/roothelper TestTheEndOfAWatchEndsItsRead": "the watch reads an inotify descriptor of the kernel",
	"internal/root/roothelper/watch TestAPathThatDoesNotAnswerHoldsNoOtherPlaceNorTheEnd": "the events come from " +
		"an inotify descriptor of the kernel, and a lock held over the look at the path holds them for good",
	"internal/root/roothelper TestTheHelperEndsWithADaemonWhoseStartFails": "it waits for a child process, read " +
		"through /proc",
	"internal/root/roothelper TestTheWatchTellsNothingOfTheFileOfACopy": "the events come from an inotify descriptor of " +
		"the kernel, and no event is told within a time the helper bounds",
	"internal/root/roothelper TestTheWatchOfABackupTellsOfItsChanges": "the events come from an inotify descriptor of " +
		"the kernel for writes on the disk",
	"internal/root/roothelper watchStand.next":       "the events come from an inotify descriptor of the kernel",
	"internal/root/roothelper watchStand.told":       "the events come from an inotify descriptor of the kernel",
	"internal/root/roothelper/watch watchStand.next": "the events come from an inotify descriptor of the kernel",
	"internal/root/roothelper/watch watchStand.told": "the events come from an inotify descriptor of the kernel",
	"internal/base/testenv RealDrive":                "it signs in to a real Drive account over https",
	"internal/base/testenv dialed.end": "net/http closes the connections of a real server in goroutines of its own, " +
		"outside any bubble",
	"internal/base/testenv WaitUntil": "it is the wait itself: outside a bubble it fails a test this table does not " +
		"name",
	"internal/content/workcopy TestDropBaseDuringATruncationLeavesNoBase": "in a bubble it hangs: the drop waits on a " +
		"sync.Mutex of the copy, which is no durable block",
	"tools/testrun TestAPartThatStandsHangsBesideOneThatWorks":  "it runs the parts of a run as child processes",
	"tools/testrun TestARunThatStandsLeavesNoProcessOfItsParts": "it runs the parts of a run as child processes",
	"tools/testrun TestARunWithTheCanaryEndsWithItsTests": "it runs the canary and the parts of a run as child " +
		"processes",
	"tools/testrun TestTheCanaryStopsARunThatStandsWithNoContainer": "it runs the canary and the parts of a run " +
		"as child processes",
	"tools/testrun alive":             "it reads /proc of a child process",
	"tools/testrun waitFor":           "it waits for child processes that write a file",
	"tools/testrun budgetStand.goes":  "it waits for child processes of the budget, however long they take",
	"tools/testrun budgetStand.tells": "it waits for child processes of the budget, however long they take",
}

func Named(dir, name string) bool { return Waits[dir+" "+name] != "" }
