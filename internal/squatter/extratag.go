// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package squatter

// SetExtraTag names what the handlers given to SetExtra belong to. The next listener keeps it, so
// ServingExtra can say what is really being served: handlers set later wait for a new listener.
func (s *Squatter) SetExtraTag(tag any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extraTag = tag
}

// ServingExtra returns the tag of the extra handlers the running listener serves and the
// listener's address; nil and "" when nothing is listening.
func (s *Squatter) ServingExtra() (tag any, addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil || s.state != StateListening {
		return nil, ""
	}
	return s.run.tag, s.run.addr
}
