package modeswitch

const (
	StepSending   = "sending"
	StepEmptying  = "emptying"
	StepBinding   = "binding"
	StepUnbinding = "unbinding"
	StepChecking  = "checking"
	StepSaving    = "saving"
)

func SwitchSteps() []string {
	return []string{StepSending, StepEmptying, StepBinding, StepUnbinding, StepChecking, StepSaving}
}
