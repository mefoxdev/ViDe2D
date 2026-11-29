package vimg

// Command is one undoable edit. Do and Undo must be exact inverses and may
// rely on the document being in the state right after the previous command
// (the history is linear).
type Command interface {
	Do(d *Doc)
	Undo(d *Doc)
	// Cost is the approximate memory the command holds, in bytes.
	Cost() int
}

type entry struct {
	cmd Command
	id  uint64
}

// History is an undo/redo stack. Undo and redo steps together are limited to
// Steps entries and Cap bytes (128 steps / 64 MiB): when
// over, the oldest undo steps (then the furthest redo steps) are forgotten.
// The newest step is always kept.
type History struct {
	Cap   int
	Steps int
	undo  []entry
	redo  []entry
	bytes int
	next  uint64
	base  uint64 // id of the state below the oldest kept command
	saved uint64
}

// NewHistory creates a history with the default limits.
func NewHistory() *History { return &History{Cap: MaxHistoryBytes, Steps: MaxHistorySteps} }

func (h *History) cost(c Command) int { return c.Cost() + 64 }

func (h *History) trim() {
	for (len(h.undo)+len(h.redo) > h.Steps || h.bytes > h.Cap) && len(h.undo)+len(h.redo) > 1 {
		if len(h.undo) > 0 {
			h.bytes -= h.cost(h.undo[0].cmd)
			h.base = h.undo[0].id // that state can no longer be returned to by undo
			h.undo[0] = entry{}
			h.undo = h.undo[1:]
		} else {
			h.bytes -= h.cost(h.redo[0].cmd)
			h.redo[0] = entry{}
			h.redo = h.redo[1:]
		}
	}
}

// Push records a command that has already been applied.
func (h *History) Push(c Command) {
	for _, e := range h.redo {
		h.bytes -= h.cost(e.cmd)
	}
	h.redo = nil
	h.next++
	h.undo = append(h.undo, entry{c, h.next})
	h.bytes += h.cost(c)
	h.trim()
}

// Do applies c and records it.
func (h *History) Do(d *Doc, c Command) {
	c.Do(d)
	d.touch()
	h.Push(c)
}

// Undo reverts the latest command; false if there is none.
func (h *History) Undo(d *Doc) bool {
	if len(h.undo) == 0 {
		return false
	}
	e := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	e.cmd.Undo(d)
	d.touch()
	h.redo = append(h.redo, e)
	h.trim()
	return true
}

// Redo re-applies the command that was undone last; false if there is none.
func (h *History) Redo(d *Doc) bool {
	if len(h.redo) == 0 {
		return false
	}
	e := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	e.cmd.Do(d)
	d.touch()
	h.undo = append(h.undo, e)
	h.trim()
	return true
}

func (h *History) CanUndo() bool { return len(h.undo) > 0 }
func (h *History) CanRedo() bool { return len(h.redo) > 0 }

// Bytes is the memory held by the recorded commands.
func (h *History) Bytes() int { return h.bytes }

// Len returns the number of undoable commands.
func (h *History) Len() int { return len(h.undo) }

// RedoLen returns the number of redoable commands.
func (h *History) RedoLen() int { return len(h.redo) }

// Clear forgets all commands; the document stays dirty until the next MarkSaved.
func (h *History) Clear() {
	h.undo, h.redo, h.bytes = nil, nil, 0
	h.next++
	h.base = h.next
	h.saved = 0 // below base: no state matches
}

func (h *History) state() uint64 {
	if len(h.undo) == 0 {
		return h.base
	}
	return h.undo[len(h.undo)-1].id
}

// MarkSaved remembers the current state as the saved one.
func (h *History) MarkSaved() { h.saved = h.state() }

// Dirty reports whether the document differs from the last MarkSaved state.
func (h *History) Dirty() bool { return h.state() != h.saved }
