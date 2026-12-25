package v1alpha1

import "testing"

func TestIgnoreDaemonSets(t *testing.T) {
	if !(DrainSpec{}).IgnoreDaemonSets() {
		t.Fatal("DaemonSets must be ignored by default")
	}
	for _, v := range []bool{false, true} {
		if (DrainSpec{IgnoreAllDaemonSets: &v}).IgnoreDaemonSets() != v {
			t.Fatalf("lost explicit option %v", v)
		}
	}
}

func TestTerminalPhases(t *testing.T) {
	for phase, want := range map[RunPhase]bool{"": false, "Unknown": false, RunPhasePending: false, RunPhaseDraining: false, RunPhaseHolding: false, RunPhaseSucceeded: true, RunPhaseFailed: true} {
		if phase.IsTerminal() != want {
			t.Errorf("run phase %q: want terminal=%v", phase, want)
		}
	}
	for phase, want := range map[NodePhase]bool{"": false, "Unknown": false, NodePhasePending: false, NodePhaseCordoning: false, NodePhaseCordoned: false, NodePhaseDrained: false, NodePhaseComplete: true, NodePhaseSkipped: true, NodePhaseFailed: true} {
		if phase.IsTerminal() != want {
			t.Errorf("node phase %q: want terminal=%v", phase, want)
		}
	}
}
