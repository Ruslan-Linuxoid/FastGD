package conflicts

import ()

const stepTakeRemote = "Drive's version taken"

const stepResealGivesWay = "reseal alone gives way"

const stepOwnRecorded = "own upload recorded"

const StrandedStep = "stranded listed"

const TakeRemoteStep = stepTakeRemote

func (c *settler) killed(step string) error {
	if c.fault == nil {
		return nil
	}
	return c.fault(step)
}
