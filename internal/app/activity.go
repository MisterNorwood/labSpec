package app

import (
	"slices"
	"time"
)

// Activity: what the scheduler is doing now (status page). Zero Task = idle.
type Activity struct {
	Task    string
	Started time.Time
	Sources []SourceState
	Step    string
}

type SourceState struct {
	Name  string
	State string
	Done  bool
	Err   bool
}

func (a *App) Activity() Activity {
	a.amu.Lock()
	defer a.amu.Unlock()
	act := a.act
	act.Sources = slices.Clone(act.Sources)
	return act
}

func (a *App) begin(task string, sources []string) {
	a.amu.Lock()
	defer a.amu.Unlock()
	a.act = Activity{Task: task, Started: time.Now()}
	for _, s := range sources {
		a.act.Sources = append(a.act.Sources, SourceState{Name: s, State: "queued"})
	}
}

func (a *App) end() {
	a.amu.Lock()
	a.act = Activity{}
	a.amu.Unlock()
}

func (a *App) sourceState(name, state string, done, failed bool) {
	a.amu.Lock()
	defer a.amu.Unlock()
	for i := range a.act.Sources {
		if a.act.Sources[i].Name == name {
			a.act.Sources[i] = SourceState{name, state, done, failed}
		}
	}
}

func (a *App) step(s string) {
	a.amu.Lock()
	a.act.Step = s
	a.amu.Unlock()
}
