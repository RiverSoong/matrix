package ui

import (
	"github.com/riversoong/matrix/internal/model"
	"github.com/vivaui/viva/gfx"
)

// Drag resolves identities through a registry rebuilt each paint, because a
// gfx.ID is a number, not the name it was declared with. Every task row registers
// itself as a source (registerSource) and every quadrant as a target
// (registerTarget); the drop callback then looks the payload up by ID.

// dragPayload is what an identity stands for: a task id for a source, a quadrant
// for a target.
type dragPayload struct {
	taskID int64
	quad   model.Quadrant
	isTask bool
}

// registerSource records that the identity of a task row drags taskID.
func (m *Model) registerSource(id gfx.ID, taskID int64) {
	m.dragMap[id.Bits()] = dragPayload{taskID: taskID, isTask: true}
}

// registerTarget records that the identity of a quadrant takes drops into quad.
func (m *Model) registerTarget(id gfx.ID, q model.Quadrant) {
	m.dragMap[id.Bits()] = dragPayload{quad: q}
}

// canDrop accepts a drop only when the target identity is a registered quadrant.
// It is a method value so the page does not allocate a closure each paint.
func (m *Model) canDrop(source, target gfx.ID) bool {
	p, ok := m.dragMap[target.Bits()]
	return ok && !p.isTask
}

// dropOn moves the dragged task into the quadrant named by the target identity.
func (m *Model) dropOn(source, target gfx.ID) {
	sp, ok := m.dragMap[source.Bits()]
	if !ok || !sp.isTask {
		return
	}
	tp, ok := m.dragMap[target.Bits()]
	if !ok || tp.isTask {
		return
	}
	m.dragTask = 0
	m.moveTask(sp.taskID, tp.quad)
}
