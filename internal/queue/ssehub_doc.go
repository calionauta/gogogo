// SSE Hub doc-scoped fan-out (split for size)
package queue

// SetDoc records which collaborative doc clientID is watching (the
// streamTag ServeStream registered with). Doc-scoped fan-out
// (BroadcastToDoc/BroadcastExceptToDoc/NotifyDoc) delivers only to clients whose
// recorded doc matches, maintaining the secondary byDoc index for O(subscribers)
// delivery. Overwrites cleanly when a client moves between docs.
func (h *SSEHub) SetDoc(clientID, docID string) {
	if clientID == "" || docID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if prev, ok := h.docOf[clientID]; ok && prev == docID {
		return
	}
	h.detachDocLocked(clientID)
	h.docOf[clientID] = docID
	members := h.byDoc[docID]
	if members == nil {
		members = make(map[string]struct{})
		h.byDoc[docID] = members
	}
	members[clientID] = struct{}{}
}

func (h *SSEHub) detachDocLocked(clientID string) {
	oldDoc, ok := h.docOf[clientID]
	if !ok {
		return
	}
	delete(h.docOf, clientID)
	members := h.byDoc[oldDoc]
	if members == nil {
		return
	}
	delete(members, clientID)
	if len(members) == 0 {
		delete(h.byDoc, oldDoc)
	}
}

// BroadcastToDoc sends data to all currently connected clients watching
// docID. This is the collaborative-docs variant of Broadcast: a shapes
// or note-text event for one doc must never reach another doc's tabs
// (cross-doc adoption corrupted both sides' views). Clients with no
// recorded doc are skipped. Drop policy is identical to Broadcast.
//
// With AttachDocBridge the event also crosses instances, so a peer tab
// served by instance B sees a join/leave/count that happened on instance A —
// without it, presence was silently per-instance: the pill said "1 online"
// while a peer sat on the same board through another pod.
func (h *SSEHub) BroadcastToDoc(data []byte, docID string) {
	if h.publishDocBridge(docID, "", data) {
		return
	}
	h.deliverDocLocal(docID, "", data)
}

// BroadcastExceptToDoc sends data to all currently connected clients
// watching docID EXCEPT excludeClientID. Same no-echo contract as
// BroadcastExcept (the originator already holds its own optimistic
// state), scoped to one doc so peers on other docs are undisturbed.
func (h *SSEHub) BroadcastExceptToDoc(data []byte, docID, excludeClientID string) {
	if h.publishDocBridge(docID, excludeClientID, data) {
		return
	}
	h.deliverDocLocal(docID, excludeClientID, data)
}

// NotifyDoc wakes subscribers watching docID with a lightweight refresh marker.
// Useful when each subscriber's stream must re-render HTML with its own
// per-viewer permissions or locale rather than broadcasting shared markup.
func (h *SSEHub) NotifyDoc(docID string) {
	if docID == "" {
		return
	}
	h.BroadcastToDoc([]byte("refresh"), docID)
}
