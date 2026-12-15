// Actress Copyright (C) 2024  Bjørn Tore Svinningen
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as
// published by the Free Software Foundation, either version 3 of the
// License, or (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package actress

import (
	"context"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// Add a new Event and it's process to the processes map.
// Check if a process for the same event is defined, if so we
// cancel the current process before we replace it with a new one.
func (p *Process) addToProcessesMap() {

	if len(p.Event) > 2 {
		switch p.Event[1] {
		case 'T':
			p.StaticProcesses.mu.Lock()
			defer p.StaticProcesses.mu.Unlock()
			if procFromProcMap, ok := p.StaticProcesses.procMap[p.Event]; ok {
				// If the there is already a root process with the same name
				// present, return an error message, and do no further processing,
				// since there should be only one root process with a given name.
				if procFromProcMap.isRoot {
					slog.Error("addToProcessMap", "on", p.Config.NodeName, "a root process with that name already exists, will not add one more, this should never happen, and will now exit", p.Event)
					os.Exit(1)
				}

				// If it is just a normal process, we stop it, so a new one can replace it.
				procFromProcMap.Stop()
			}

			p.StaticProcesses.procMap[p.Event] = p
			return
		case 'D':
			p.DynamicProcesses.mu.Lock()
			defer p.DynamicProcesses.mu.Unlock()
			if procFromProcMap, ok := p.DynamicProcesses.procMap[p.Event]; ok {
				procFromProcMap.Stop()
			}

			p.DynamicProcesses.procMap[p.Event] = p
			return
		case 'C':
			p.CustomProcesses.mu.Lock()
			defer p.CustomProcesses.mu.Unlock()
			if procFromProcMap, ok := p.CustomProcesses.procMap[p.Event]; ok {
				procFromProcMap.Stop()
			}
			p.CustomProcesses.procMap[p.Event] = p
			return
		case 'R':
			p.ErrorProcesses.mu.Lock()
			defer p.ErrorProcesses.mu.Unlock()
			if procFromProcMap, ok := p.ErrorProcesses.procMap[p.Event]; ok {
				procFromProcMap.Stop()
			}
			p.ErrorProcesses.procMap[p.Event] = p
			return
		case 'S':
			p.supervisorProcesses.mu.Lock()
			defer p.supervisorProcesses.mu.Unlock()
			if procFromProcMap, ok := p.supervisorProcesses.procMap[p.Event]; ok {
				procFromProcMap.Stop()
			}
			p.supervisorProcesses.procMap[p.Event] = p
			return
		}
	}
}

// Delete an Event and it's process from the processes map.
func (p *Process) deleteFromProcessesMap() {
	// Check if a process for the same event is defined, and if so we
	// cancel the current process before we replace it with a new one.

	if len(p.Event) > 2 {

		switch p.Event[1] {
		case 'T':
			// slog.Error("", "msg", fmt.Errorf("not allowed to delete static process"))
		case 'D':
			p.DynamicProcesses.mu.Lock()
			delete(p.DynamicProcesses.procMap, p.Event)
			p.DynamicProcesses.mu.Unlock()
		case 'C':
			p.CustomProcesses.mu.Lock()
			delete(p.CustomProcesses.procMap, p.Event)
			p.CustomProcesses.mu.Unlock()
		case 'R':
			p.ErrorProcesses.mu.Lock()
			delete(p.ErrorProcesses.procMap, p.Event)
			p.ErrorProcesses.mu.Unlock()
		case 'S':
			p.supervisorProcesses.mu.Lock()
			delete(p.supervisorProcesses.procMap, p.Event)
			p.supervisorProcesses.mu.Unlock()
		default:
			slog.Error("deleteFromProcessMap", "on", p.Config.NodeName, "process not T/D/C/R/S, this should never happen, and will now exit", p.Event)
		}
	}
}

type pidnr int
type PidVsProcMap map[pidnr]*Process

// Holds information about the relation between a pid and it's process.
type pidToProc struct {
	mu sync.Mutex
	mp PidVsProcMap
}

// Create and return a new *pidToProc struct.
func newPidToProc() *pidToProc {
	p := pidToProc{
		mp: make(PidVsProcMap),
	}
	return &p
}

// Is the main counter used for assigning Nr to events.
type eventNr struct {
	mu sync.Mutex
	nr int
}

// Create and return a new *eventNr struct.
// This function is normally used only when creatiing the root process.
// The child processes will inherit the eventNr from the root process
// when the newProcess function is called.
func newEventNr(start int) *eventNr {
	return &eventNr{nr: start}
}

// Add a pid and process to the map.
func (p *pidToProc) add(pid pidnr, proc *Process) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mp[pid] = proc
}

// Delete a pid and process from the map.
func (p *pidToProc) remove(pid pidnr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.mp, pid)
}

// // Get the *Process based on the pid.
// func (p *pidToProc) getProc(pid pidnr) *Process {
// 	p.mu.Lock()
// 	defer p.mu.Unlock()
// 	proc, ok := p.mp[pid]
// 	if !ok {
// 		return nil
// 	}
// 	return proc
// }

// Return a copy of the pid vs *Processes map.
func (p *pidToProc) copyOfMap() *PidVsProcMap {
	m := make(PidVsProcMap)

	p.mu.Lock()
	defer p.mu.Unlock()

	for pid, proc := range p.mp {
		m[pid] = proc
	}

	return &m
}

type pids struct {
	mu     sync.Mutex
	nr     pidnr
	toProc pidToProc
}

// Create and return a new *pids struct.
func newPids() *pids {
	p := pids{
		nr:     0,
		toProc: *newPidToProc(),
	}

	return &p
}

// Will return the next pidnr for a new process.
func (p *pids) next() pidnr {
	p.mu.Lock()
	nr := p.nr
	p.nr++
	p.mu.Unlock()

	return nr
}

// Process defines a process.
type Process struct {
	// Process function.
	fn func()
	// Channel to signal that the process is ready.
	readyCh chan struct{} `json:"-"`
	// Ensures readyCh is closed at most once to avoid races/double-close
	readyOnce sync.Once
	// How long WaitForReady waits for the process function to call SignalReady
	// before assuming it forgot, and continuing anyway. 0 means defaultReadyTimeout.
	// An actor that must be genuinely ready before startup continues (eg. a NATS
	// subscriber, where starting-but-not-subscribed silently drops events) sets a
	// longer value so the real signal arrives before the timeout fabricates one.
	ReadyTimeout time.Duration
	// Channel to receive events into the process function.
	InCh chan Event `json:"-"`
	// Channel to send events to be picked up by other processes.
	StaticEventCh chan Event `json:"-"`
	// Channel to send error events.
	ErrorEventCh chan Event `json:"-"`
	// Channel for getting the result in tests.
	TestCh chan Event `json:"-"`
	// Channel to use for routing events for dynamic processes.
	DynamicEventCh chan Event `json:"-"`
	// Channel to use for routing events for custom processes.
	CustomEventCh chan Event `json:"-"`
	// Channel to use for routing supervisor events
	SupervisorEventCh chan Event `json:"-"`
	// The event type for the process.
	Event EventName
	// Map for staticProcess information.
	StaticProcesses *processes
	// Map of dynamic processes
	DynamicProcesses *processes
	// Map of custom processes
	CustomProcesses *processes
	// Map errProcess information
	ErrorProcesses *processes
	// Map of supervisor processes
	supervisorProcesses *processes
	// The main counter used for assigning Nr to events.
	EventNr *eventNr
	// Is this the root process.
	isRoot bool
	// Holding all configuration settings.
	Config *Config
	// process ID struct
	pids *pids
	// PID of the process
	PID pidnr
	// The context of the process
	Ctx context.Context `json:"-"`
	// Cancel func for context of the process
	Cancel context.CancelFunc `json:"-"`
}

// NewRootProcess will prepare and return the root process
// which holds all the core elements needed, like the main
// channels for events and errors, and varouis registers or
// maps holding information about the system. Later created
// processes will reference these elements when they are
// created.
// The root process will also start up all the essential other
// processes needed, like the event router, and various standard
// error handling processes.
func NewRootProcess(ctx context.Context, fn ETFunc, conf *Config) *Process {
	ctx, cancel := context.WithCancel(ctx)

	// Initialize slog based on configured log level string
	// Allowed values: debug, info, error, fatal, none.
	// Map unknown values to info.
	levelVar := new(slog.LevelVar)
	levelStr := ""
	if v, ok := os.LookupEnv("LOGLEVEL"); ok {
		// Environment always wins to allow global overrides in tests/runs
		levelStr = v
	} else {
		levelStr = conf.LogLevel
	}
	switch strings.ToLower(levelStr) {
	case "debug":
		levelVar.Set(slog.LevelDebug)
	case "info":
		levelVar.Set(slog.LevelInfo)
	case "error":
		levelVar.Set(slog.LevelError)
	case "fatal":
		// slog has no fatal level; use error and rely on explicit exits for fatal paths
		levelVar.Set(slog.LevelError)
	case "none":
		// Disable all logs by setting a very high level
		levelVar.Set(slog.Level(1000))
	default:
		levelVar.Set(slog.LevelInfo)
	}
	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: levelVar})
	slog.SetDefault(slog.New(handler))

	p := Process{
		fn:                  nil,
		InCh:                make(chan Event, 10),
		StaticEventCh:       make(chan Event, 10),
		ErrorEventCh:        make(chan Event, 10),
		TestCh:              make(chan Event, 10),
		DynamicEventCh:      make(chan Event, 10),
		CustomEventCh:       make(chan Event, 10),
		SupervisorEventCh:   make(chan Event, 10),
		Event:               ETRoot,
		StaticProcesses:     newProcesses(),
		DynamicProcesses:    newProcesses(),
		CustomProcesses:     newProcesses(),
		ErrorProcesses:      newProcesses(),
		supervisorProcesses: newProcesses(),
		EventNr:             newEventNr(0),
		isRoot:              true,
		Config:              conf,
		pids:                newPids(),
		Ctx:                 ctx,
		Cancel:              cancel,
	}

	if p.Config.NodeName == "" || p.Config.NodeName == "replaceme" {
		slog.Error("NewRootProcess", "Config.NodeName should be set", p.Config.NodeName)
	}

	p.PID = p.pids.nr

	if fn != nil {
		p.fn = fn(ctx, &p)
	}

	// Register and start all the standard child processes of root.
	//
	// When starting Root, all the needed processes to handle the system are not
	// yet started. For example both the ESRouter and the ESProcesses, and the
	// Error processes are needed to be able to register processes in the
	// ESProcesses process.
	// To be able to register the processes with the esProcesses actor we store
	// the information about each process started in a slice, so when all
	// processes are started we can go through each element of the slice and
	// use the information to register all the processes in ESProcesses.
	pi := newRegisterProcessInfo()

	// Starting error handling processes.
	NewProcess(ctx, &p, ERLog, erLogFn).actForRoot(pi)
	NewProcess(ctx, &p, ERTest, erTestFn).actForRoot(pi)
	NewProcess(ctx, &p, ERNone, erNoneFn).actForRoot(pi)
	NewProcess(ctx, &p, ETPrint, etPrintFn).actForRoot(pi)

	{
		p := NewProcess(ctx, &p, ETRouter, nil)
		p.fn = eventRouterFn(p.StaticProcesses, p.StaticEventCh)(ctx, p)
		p.Act()
	}
	{
		p := NewProcess(ctx, &p, ERRouter, nil)
		p.fn = eventRouterFn(p.ErrorProcesses, p.ErrorEventCh)(ctx, p)
		p.Act()
	}
	{
		p := NewProcess(ctx, &p, EDRouter, nil)
		p.fn = eventRouterFn(p.DynamicProcesses, p.DynamicEventCh)(ctx, p)
		p.Act()
	}
	{
		p := NewProcess(ctx, &p, ECRouter, nil)
		p.fn = eventRouterFn(p.CustomProcesses, p.CustomEventCh)(ctx, p)
		p.Act()
	}
	{
		p := NewProcess(ctx, &p, ESRouter, nil)
		p.fn = eventRouterFn(p.supervisorProcesses, p.SupervisorEventCh)(ctx, p)
		p.Act()
	}

	NewProcess(ctx, &p, ESProcesses, esProcessesFn()).actForRoot(pi)

	// Starting the remainding processes.
	NewProcess(ctx, &p, ETOsSignal, etOsSignalFn).actForRoot(pi)
	NewProcess(ctx, &p, ETTestCh, etTestChFn).actForRoot(pi)
	NewProcess(ctx, &p, ETPid, etPidFn).actForRoot(pi)
	NewProcess(ctx, &p, ETReadFile, ETReadFileFn).actForRoot(pi)

	NewProcess(ctx, &p, ETDone, etDoneFn).actForRoot(pi)
	NewProcess(ctx, &p, ETExit, etExitFn).actForRoot(pi)
	NewProcess(ctx, &p, ETPidGetAll, etPidGetAllFn).actForRoot(pi)

	// TODO: As of now the supervisor is just an idea,
	// 		 so I comment out this registering for later.
	//
	// RegisterProcessesInESProcesses(&p, pi)

	return &p
}

// RegisterProcessesInESProcesses register all the processes in ESProcesses.
func RegisterProcessesInESProcesses(p *Process, pi *registerProcessInfo) {
	// // Register all the processes in ESProcesses.
	// for _, md := range *pi {
	// 	func() {
	// 		syncCh := make(chan struct{})
	// 		syncP := NewProcess(p.Ctx, p, EDSync,  EDSyncFn(syncCh))
	// 		syncP.Act()
	// 		defer syncP.Stop()
	//
	// 		b, err := cbor.Marshal(md)
	// 		if err != nil {
	// 			log.Fatalf("error: NewRootProcess: failed to marshal map data: %v", err)
	// 		}
	//
	// 		fmt.Printf("HELLOHELLOHELLOHELLOHELLO: %v\n", md)
	//
	// 		p.AddEvent(Event{
	// 			Name: ESProcesses,
	//
	// 			Instruction: InstructionESProcessesAdd,
	// 			Data:        b,
	// 			NextEvent: &Event{
	// 				Name: EDSync,
	// 			},
	// 		})
	//
	// 		<-syncCh
	// 	}()
	// }
}

// Used for storing information about the processes to be registered in ESProcesses
// when starting the root process.
type registerProcessInfo []esProcessesMapDataIn

// Create and return a new *registerProcessInfo struct.
func newRegisterProcessInfo() *registerProcessInfo {
	pi := registerProcessInfo{}
	return &pi
}

// NewProcess will prepare and return a *Process. It will copy
// channels and map structures from the root process.
func NewProcess(ctx context.Context, parentP *Process, event EventName, fn ETFunc) *Process {
	ctx, cancel := context.WithCancel(ctx)
	p := Process{
		fn:                nil,
		InCh:              make(chan Event, 10),
		StaticEventCh:     parentP.StaticEventCh,
		ErrorEventCh:      parentP.ErrorEventCh,
		TestCh:            parentP.TestCh,
		DynamicEventCh:    parentP.DynamicEventCh,
		CustomEventCh:     parentP.CustomEventCh,
		SupervisorEventCh: parentP.SupervisorEventCh,
		Event:             event,

		StaticProcesses:     parentP.StaticProcesses,
		DynamicProcesses:    parentP.DynamicProcesses,
		CustomProcesses:     parentP.CustomProcesses,
		ErrorProcesses:      parentP.ErrorProcesses,
		supervisorProcesses: parentP.supervisorProcesses,
		EventNr:             parentP.EventNr,
		isRoot:              false,
		Config:              parentP.Config,
		pids:                parentP.pids,
		PID:                 parentP.pids.next(),
		Ctx:                 ctx,
		Cancel:              cancel,
	}

	if fn != nil {
		p.fn = fn(ctx, &p)
	}
	return &p
}

// AddEvent will deliver the event to the correct router based
// on the specified type of the Event.
// If the event is to be delivered to a remote node, AddEvent will also
// take care of that and ship the event off to the ETRemote process.
func (p *Process) AddEvent(event Event) {
	// NOTE:
	// The AddEvent can possibly block when delivering. Putting a buffer here can hide
	// a problem elsewhere. For example a slow actor, or other. Will keep it as it is now,
	// with potential block, and rather make changes if it becomes a problem.

	if event.NextEvent != nil {
		event.NextEvent = copyNextEventChain(event.NextEvent)
	}

	eventNr := p.IncrementEventNr()
	event.Nr = eventNr

	if event.DstNode != p.Config.NodeName && event.DstNode != "" {

		// Allocate explicitly inside this branch so the 160-byte `event`
		// parameter does not escape to the heap on AddEvent call.
		e := new(Event)
		*e = event
		//e.SrcNode = p.Config.NodeName

		remoteEv := Event{
			Name:      ETRemote,
			Nr:        eventNr,
			NextEvent: e,
		}

		//if slog.Default().Enabled(context.TODO(), slog.LevelDebug) {
		//	slog.Debug("AddEvent", "on", p.Config.NodeName, "wrapping event nr", event.Nr, "in ETRemote, event.DstNode", event.DstNode)
		//}
		p.addEventStatic(remoteEv)
		return
	}
	// -------------------------------------------------------------

	s := string(event.Name)
	if len(s) < 2 {
		slog.Error("AddEvent", "unknown event.Name, to short, should be at least length of 2", event.Name)
		return
	}
	if s[0] != 'E' {
		slog.Error("AddEvent", "unknown event.Name, should start with E", event.Name)
		return
	}
	switch s[1] {
	case 'T': // ET*
		event.EventType = Static
		p.addEventStatic(event)
		return
	case 'R': // ER*
		event.EventType = Error
		p.addEventError(event)
		return
	case 'D': // ED*
		event.EventType = Dynamic
		p.addEventDynamic(event)
		return
	case 'C': // EC*
		event.EventType = Custom
		p.addEventCustom(event)
		return
	case 'S': // ES*
		event.EventType = Supervisor
		p.addEventSuperVisor(event)
		return
	default:
		slog.Error("AddEvent", "unknown event.Name, got default case, should start with E", event.Name)
	}
}

// Will add an event to be handled by the processes.
func (p *Process) addEventSuperVisor(event Event) {
	select {
	case p.SupervisorEventCh <- event:
	default:
		select {
		case p.SupervisorEventCh <- event:
		case <-time.After(time.Second * 5):
			slog.Error("addEventSuperVisor", "TIMEOUT: reason...one of the later AddEvent commands probably are not working well. Check the debug output", event)
		}
	}
}

// Will add an event to be handled by the processes.
func (p *Process) addEventStatic(event Event) {
	//if slog.Default().Enabled(context.TODO(), slog.LevelDebug) {
	//	slog.Debug("addEventStatic", "[1 of 2] before adding event to StaticEventCh on", p.Config.NodeName, "event", CopyEventFields(&event))
	//}

	select {
	case p.StaticEventCh <- event:
		//if slog.Default().Enabled(context.TODO(), slog.LevelDebug) {
		//	slog.Debug("addEventStatic", "[2 of 2] added event to StaticEventCh on", p.Config.NodeName, "event", CopyEventFields(&event))
		//}
		//
	// Since most events will be put directly on the StaticEventCh in a normal
	// situation, we put a the time.After into a default case to avoid an extra
	// allocation for each event handled which is what happens with time.After.
	default:
		select {
		case p.StaticEventCh <- event:
		case <-time.After(time.Second * 5):
			slog.Error("addEventStatic", "TIMEOUT: reason...one of the later AddEvent commands probably are not working well. Check the debug output", event)
		}
	}
}

// Will add an event to be handled by the processes.
func (p *Process) addEventDynamic(event Event) {
	//if slog.Default().Enabled(context.TODO(), slog.LevelDebug) {
	//	slog.Debug("addEventDynamic", "[1 of 2] on", p.Config.NodeName, "event", CopyEventFields(&event))
	//}
	select {
	case p.DynamicEventCh <- event:
	default:
		select {
		case p.DynamicEventCh <- event:
		case <-time.After(time.Second * 5):
			slog.Error("addEventDynamic", "TIMEOUT: reason...one of the later AddEvent commands probably are not working well. Check the debug output", event)
		}
	}

	//if slog.Default().Enabled(context.TODO(), slog.LevelDebug) {
	//	slog.Debug("addEventDynamic", "[2 of 2] on", p.Config.NodeName, "event", CopyEventFields(&event))
	//}
}

// Will add an event to be handled by the processes.
func (p *Process) addEventCustom(event Event) {
	select {
	case p.CustomEventCh <- event:
	default:
		select {
		case p.CustomEventCh <- event:
		case <-time.After(time.Second * 5):
			slog.Error("addEventCustom", "TIMEOUT: reason...one of the later AddEvent commands probably are not working well. Check the debug output", event)
		}
	}

}

// Will add an error to be handled by the error processes.
func (p *Process) addEventError(event Event) {
	select {
	case p.ErrorEventCh <- event:
	default:
		select {
		case p.ErrorEventCh <- event:
		case <-time.After(time.Second * 5):
			slog.Error("addEventError", "TIMEOUT: reason...one of the later AddEvent commands probably are not working well. Check the debug output", event)
		}
	}
}

// Act will start the ETFunc attached to the process.
//
// If no ETFunc is defined for the process will just return
// after calling this function. The process can still be used
// and we can communicate with it via it's channels.
func (p *Process) Act() error {
	if p.Config.LogLevel != "none" {
		log.Printf("on node %v: Starting actor for Name: %v\n", p.Config.NodeName, p.Event)
	}

	p.pids.toProc.add(p.PID, p)

	p.addToProcessesMap()

	if p.fn != nil {
		// Create a channel to signal that the process is ready.
		// This will either be close by the user inside the p.fn function,
		// or by timeout, incase the user forgot to put in the calling of
		// theSignalReady function.
		p.readyCh = make(chan struct{})

		go func() {
			p.fn()
		}()

		p.WaitForReady()
	}

	return nil
}

// SignalReady that the function is ready.
func (p *Process) SignalReady() {
	// Close the channel exactly once; multiple calls are no-ops
	p.readyOnce.Do(func() {
		if p.readyCh != nil {
			close(p.readyCh)
		}
	})
}

// defaultReadyTimeout is how long WaitForReady waits for SignalReady before
// assuming the process function forgot to signal, and continuing anyway.
const defaultReadyTimeout = time.Millisecond * 5

// WaitForReady waits for the process function to be ready and started for the specific process.
func (p *Process) WaitForReady() {
	if p.readyCh != nil {
		timeout := p.ReadyTimeout
		if timeout == 0 {
			timeout = defaultReadyTimeout
		}
		select {
		// If the channel is closed by the user inside the p.fn function, the process function is started.
		case <-p.readyCh:
			if slog.Default().Enabled(p.Ctx, slog.LevelDebug) {
				slog.Debug("WaitForReady", "is ready", p.Event, "on node", p.Config.NodeName)
			}
		// If the timeout is reached, the process function either forgot to call
		// SignalReady or is still starting. Startup continues assuming it is ready,
		// but this is now logged as a warning, since continuing past a process that
		// is not actually ready can silently drop work. Actors that need real
		// readiness set a longer ReadyTimeout so the real signal comes first.
		case <-time.After(timeout):
			slog.Warn("WaitForReady", "did not signal ready within timeout, assuming ready", p.Event, "on node", p.Config.NodeName, "timeout", timeout)
		}
	}
}

// actForRoot is similar to the Act function, but it is used for starting the root process
// so we can register the processes in ESProcesses after all the processes are started.
func (p *Process) actForRoot(pi *registerProcessInfo) error {

	if p.Config.LogLevel != "none" {
		log.Printf("on node %v: ROOT ACTOR: Starting actor for Name: %v\n", p.Config.NodeName, p.Event)
	}
	p.pids.toProc.add(p.PID, p)

	p.addToProcessesMap()

	if p.fn != nil {
		go p.fn()
	}

	toRegister := esProcessesMapDataIn{
		Name: p.Event,
	}

	*pi = append(*pi, toRegister)

	return nil

}

// Stop will Cancel the context attached to the process.
// Will delete the process from the processes map.
// Will delete the pid from the pids map.
func (p *Process) Stop() error {
	p.Cancel()
	p.deleteFromProcessesMap()
	p.pids.toProc.remove(p.PID)

	return nil
}

// IncrementEventNr atomically increments the shared event counter and returns the new value.
func (p *Process) IncrementEventNr() int {
	if p.EventNr == nil {
		p.EventNr = newEventNr(0)
	}
	p.EventNr.mu.Lock()
	defer p.EventNr.mu.Unlock()
	p.EventNr.nr++
	return p.EventNr.nr
}

// CurrentEventNr returns the current value of the shared event counter without modifying it.
func (p *Process) CurrentEventNr() int {
	if p.EventNr == nil {
		return 0
	}
	p.EventNr.mu.Lock()
	defer p.EventNr.mu.Unlock()
	return p.EventNr.nr
}
