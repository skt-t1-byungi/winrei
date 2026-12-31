//go:build winrei_uia

package desktop

import (
	"crypto/rand"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	v1 "github.com/skt-t1-byungi/winrei/internal/contract/v1"
	"golang.org/x/sys/windows"
)

// Automation belongs to one managed GUI job. Serialize Inspect and Close.
// The worker keeps COM references alive between connections, never a copy
// of the user's edit text.
type Automation struct{ work chan func(*automationSession) }

type automationSession struct {
	client, walker *automationObject
	window         *stamp
	refs           map[string]elementRef
	hits           [2]*automationObject
}

type elementRef struct {
	node               *automationObject
	role, automationID string
}

func (s *automationSession) forget() {
	s.clearHits()
	for _, ref := range s.refs {
		ref.node.release()
	}
	s.refs = nil
	s.window = nil
}

func automationWorker(work <-chan func(*automationSession)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var s automationSession
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err == nil || err == syscall.Errno(1) { // S_FALSE
		defer windows.CoUninitialize()
		if s.client = newAutomation(); s.client != nil {
			defer s.client.release()
			// RawViewWalker exposes password ancestors too. Never descend into one.
			if s.client.call(16, uintptr(unsafe.Pointer(&s.walker))) {
				defer s.walker.release()
			}
		}
	}
	defer s.forget()
	for fn := range work {
		fn(&s)
	}
}

func (a *Automation) Close() {
	if a.work != nil {
		close(a.work)
		a.work = nil
	}
}

func (a *Automation) Inspect(h windows.Handle, w Window, q v1.Interaction, admit func() error) (out v1.Observation, err error) {
	if !q.Valid() || q.Kind == "status" || admit == nil || w.stamp == nil {
		return out, errAutomation
	}
	if a.work == nil {
		a.work = make(chan func(*automationSession))
		go automationWorker(a.work)
	}
	done := make(chan struct{})
	a.work <- func(s *automationSession) {
		defer close(done)
		if s.walker == nil {
			err = errAutomation
			return
		}
		out, err = s.inspect(h, w, q, admit)
	}
	<-done
	return
}

var (
	ancestor      = user.NewProc("GetAncestor")
	enabledWindow = user.NewProc("IsWindowEnabled")
)

// Only use this process's visible, non-secret descendants of this exact
// window. In particular a same-process owned dialog is a different root.
func (o *automationObject) scope(w Window) (bool, error) {
	pid := o.integer(20)
	if pid < 0 {
		return false, errStale
	}
	if uint32(pid) != w.pid {
		return false, nil
	}
	password, offscreen := o.integer(35), o.integer(38)
	if password < 0 || offscreen < 0 {
		return false, errStale
	}
	if password != 0 || offscreen != 0 {
		return false, nil
	}
	var hwnd windows.HWND
	if !o.call(36, uintptr(unsafe.Pointer(&hwnd))) {
		return false, errStale
	}
	if hwnd == 0 || hwnd == w.Handle {
		return true, nil
	}
	root, _, _ := ancestor.Call(uintptr(hwnd), 2) // GA_ROOT
	return root == uintptr(w.Handle), nil
}

func (o *automationObject) visibleIn(w Window) bool {
	ok, _ := o.scope(w)
	return ok
}

type candidate struct {
	node *automationObject
	data v1.Element
}

type candidates []candidate

func (c candidates) release() {
	for _, e := range c {
		e.node.release()
	}
}

// Bound both visited nodes and depth. A partial scan cannot establish a
// unique AutomationId. Every retained child owns a reference.
func (s *automationSession) scan(w Window) (candidates, error) {
	var root *automationObject
	if !s.client.call(6, uintptr(w.Handle), uintptr(unsafe.Pointer(&root))) || root == nil {
		return nil, errAutomation
	}
	defer root.release()
	var hwnd windows.HWND
	if !root.visibleIn(w) || !root.call(36, uintptr(unsafe.Pointer(&hwnd))) || hwnd != w.Handle {
		return nil, errStale
	}
	var out candidates
	visited := 0
	var visit func(*automationObject, int) error
	visit = func(node *automationObject, depth int) error {
		visited++
		if visited > 256 || depth > 32 {
			return errAutomation
		}
		if ok, err := node.scope(w); !ok {
			return err
		}
		kind := node.integer(21)
		if kind < 0 {
			return errStale
		}
		switch kind {
		case 50032, 50037: // nested windows and non-client title bars
			return nil
		case 50007, 50024, 50029: // list, tree and grid rows can be recycled
			return nil
		}
		if role := roles[kind]; role != "" {
			if len(out) >= 128 {
				return errAutomation
			}
			var omitted bool
			id, err := node.text(29, 256, &omitted)
			if err != nil {
				return err
			}
			node.call(1) // AddRef for out
			out = append(out, candidate{node, v1.Element{Role: role, AutomationID: id, Omitted: omitted}})
		}
		return s.children(node, depth+1, visit)
	}
	if err := s.children(root, 1, visit); err != nil {
		out.release()
		return nil, err
	}
	return out, nil
}

// Walk with GetFirstChildElement and GetNextSiblingElement, so an app
// cannot force us to materialize an unbounded FindAll result.
func (s *automationSession) children(parent *automationObject, depth int, visit func(*automationObject, int) error) error {
	var cur *automationObject
	if !s.walker.call(4, uintptr(unsafe.Pointer(parent)), uintptr(unsafe.Pointer(&cur))) {
		return errAutomation
	}
	for cur != nil {
		if err := visit(cur, depth); err != nil {
			cur.release()
			return err
		}
		var next *automationObject
		ok := s.walker.call(6, uintptr(unsafe.Pointer(cur)), uintptr(unsafe.Pointer(&next)))
		cur.release()
		if !ok {
			return errAutomation
		}
		cur = next
	}
	return nil
}

var roles = map[int32]string{
	50000: "button", 50002: "checkbox", 50004: "edit", 50005: "link", 50020: "text",
}

func (c candidates) selectOne(match func(candidate) bool) (candidate, error) {
	var pick candidate
	count := 0
	for _, e := range c {
		if match(e) {
			pick = e
			count++
		}
	}
	if count != 1 {
		return candidate{}, errStale
	}
	return pick, nil
}

func (s *automationSession) find(c candidates, w Window, ref, automationID string) (candidate, error) {
	if automationID != "" {
		return c.selectOne(func(e candidate) bool { return e.data.AutomationID == automationID })
	}
	e, err := s.resolve(c, w, ref)
	if err != nil {
		s.retire(ref)
	}
	return e, err
}

func (s *automationSession) retire(ref string) {
	if old, ok := s.refs[ref]; ok {
		delete(s.refs, ref)
		old.node.release()
	}
}

// Read-only polling keeps the original COM reference even if a provider
// temporarily fails to answer. A fresh element with the same ID never suffices.
func (s *automationSession) resolve(c candidates, w Window, ref string) (candidate, error) {
	old, ok := s.refs[ref]
	if !ok || s.window != w.stamp || !old.node.visibleIn(w) {
		return candidate{}, errStale
	}
	e, err := c.selectOne(func(e candidate) bool {
		return old.role == e.data.Role && old.automationID == e.data.AutomationID && s.client.same(old.node, e.node)
	})
	if err != nil {
		return candidate{}, err
	}
	e.data.ID = ref
	return e, nil
}

// describe returns a freshly queried pattern. Never retain it between
// actions. A disabled element may be observed but never acted on.
func (e *candidate) describe(w Window) (*automationObject, error) {
	o := e.node
	if !o.visibleIn(w) {
		return nil, errStale
	}
	var err error
	d := &e.data
	if d.Name, err = o.text(23, 4096, &d.Omitted); err != nil {
		return nil, err
	}
	enabled := o.integer(28)
	if enabled < 0 {
		return nil, errStale
	}
	d.Enabled = enabled == 1
	var p *automationObject
	switch d.Role {
	case "button", "link":
		p = o.pattern(invokePattern)
		d.CanInvoke = d.Enabled && p != nil
	case "edit":
		p = o.pattern(valuePattern)
		if p != nil {
			d.Value, err = p.text(4, 4096, &d.Omitted)
			d.CanSet = d.Enabled && p.integer(5) == 0
		}
	case "checkbox":
		p = o.pattern(togglePattern)
		if p != nil {
			d.Checked = toggleState(p.integer(4))
			if d.Checked == "" {
				err = errAutomation
			}
			d.CanToggle = d.Enabled && (d.Checked == "on" || d.Checked == "off")
		}
	}
	if err != nil || !o.visibleIn(w) {
		p.release()
		return nil, errAutomation
	}
	return p, nil
}

func (s *automationSession) inspect(h windows.Handle, w Window, q v1.Interaction, admit func() error) (v1.Observation, error) {
	out := v1.Observation{Selection: q.Selection, ActionID: q.ActionID}
	if err := Check(h, w); err != nil {
		return out, err
	}
	c, err := s.scan(w)
	if err != nil {
		s.forget()
		return out, err
	}
	defer c.release()
	if q.Kind == "elements" {
		s.forget()
		s.window = w.stamp
		s.refs = make(map[string]elementRef)
		for _, e := range c {
			p, err := e.describe(w)
			if err != nil {
				s.forget()
				return v1.Observation{}, err
			}
			p.release()
			e.data.ID = rand.Text()
			out.Elements = append(out.Elements, e.data)
			e.node.call(1)
			s.refs[e.data.ID] = elementRef{e.node, e.data.Role, e.data.AutomationID}
		}
		if err := Check(h, w); err != nil {
			s.forget()
			return v1.Observation{}, err
		}
		// Last-input and authorization can change during provider reads.
		if err := admit(); err != nil {
			s.forget()
			return v1.Observation{}, err
		}
		out.State = "observed"
		return out, nil
	}
	var before v1.Element
	if q.Watch != "" {
		if before, err = s.read(c, w, q.Watch); err != nil {
			s.retire(q.Watch)
			return out, err
		}
	}
	e, err := s.find(c, w, q.Element, q.AutomationID)
	if err != nil {
		return out, err
	}
	p, err := e.describe(w)
	if err != nil {
		return out, err
	}
	defer p.release()
	if !allowed(e.data, q) || p == nil {
		return out, errAutomation
	}
	var args []uintptr
	if q.Kind == "value" {
		value, err := windows.UTF16PtrFromString(q.Value)
		if err != nil {
			return out, errAutomation
		}
		arg, _, _ := allocString.Call(uintptr(unsafe.Pointer(value)))
		if arg == 0 {
			return out, errAutomation
		}
		defer freeString.Call(arg)
		args = []uintptr{arg}
	}
	if ok, _, _ := enabledWindow.Call(uintptr(w.Handle)); ok == 0 || e.node.integer(28) != 1 || !e.node.visibleIn(w) {
		return out, errStale
	}
	// A provider can change state while the other attributes are read.
	if q.Kind == "checked" && toggleState(p.integer(4)) != e.data.Checked || q.Kind == "value" && p.integer(5) != 0 {
		return out, errStale
	}
	if err := Check(h, w); err != nil {
		return out, err
	}
	if err := admit(); err != nil {
		return out, err
	}
	// Each typed interface starts with its own method after IUnknown.
	// A failing HRESULT cannot prove non-delivery.
	switch {
	case q.Kind == "checked" && e.data.Checked == q.Value:
		out.State = "unchanged"
	case p.call(3, args...):
		out.State = "dispatched"
	default:
		out.State = "unknown"
		return out, nil
	}
	if q.Kind == "checked" && out.State == "dispatched" {
		// UIA Toggle can cycle to an indeterminate third state. Never
		// issue a corrective second toggle. Verify the original provider.
		if Check(h, w) != nil || admit() != nil || !e.node.visibleIn(w) {
			out.Change = "unavailable"
			return out, nil
		}
		actual := toggleState(p.integer(4))
		if actual == "" || Check(h, w) != nil || admit() != nil {
			out.Change = "unavailable"
			return out, nil
		}
		if actual != q.Value {
			out.Change = "mismatch"
			return out, nil
		}
	}
	if q.Watch != "" {
		s.watch(h, w, before, time.Duration(q.WaitMS)*time.Millisecond, admit, &out)
	}
	return out, nil
}

func toggleState(n int32) string {
	switch n {
	case 0:
		return "off"
	case 1:
		return "on"
	case 2:
		return "mixed"
	}
	return ""
}

func allowed(d v1.Element, q v1.Interaction) bool {
	if !d.Enabled {
		return false
	}
	switch q.Kind {
	case "checked":
		return d.CanToggle && (d.Checked == "on" || d.Checked == "off")
	case "value":
		return d.CanSet
	case "invoke":
		return d.CanInvoke
	}
	return false
}

func (s *automationSession) read(c candidates, w Window, id string) (v1.Element, error) {
	e, err := s.resolve(c, w, id)
	if err != nil {
		return v1.Element{}, err
	}
	p, err := e.describe(w)
	p.release()
	return e.data, err
}

func (s *automationSession) watch(h windows.Handle, w Window, before v1.Element, wait time.Duration, admit func() error, out *v1.Observation) {
	out.Change = "timeout"
	defer func() {
		if out.Change == "unavailable" {
			s.retire(before.ID)
		}
	}()
	end := time.Now().Add(wait)
	for time.Now().Before(end) {
		if Check(h, w) != nil || admit() != nil {
			out.Change = "unavailable"
			return
		}
		c, err := s.scan(w)
		var after v1.Element
		if err == nil {
			after, err = s.read(c, w, before.ID)
			c.release()
		}
		if Check(h, w) != nil || admit() != nil {
			out.Change = "unavailable"
			return
		}
		// Only retry observation. A busy provider or disappearing sibling
		// can interrupt traversal, but a retired target must never be rebound.
		if err != nil {
			out.Change = "unavailable"
		} else {
			out.Change = "timeout"
			if after != before && time.Now().Before(end) {
				out.Change = "changed"
				out.Elements = []v1.Element{after}
				return
			}
		}
		time.Sleep(min(time.Until(end), 50*time.Millisecond))
	}
}
