package api

import "net/http"

// host returns facts about the machine Docker runs on.
func (s *Server) host(w http.ResponseWriter, r *http.Request) {
	host, err := s.node.Host(r.Context())
	if err != nil {
		s.dockerError(w, "host info", err)
		return
	}
	writeJSON(w, http.StatusOK, host)
}

// disk returns Docker's disk use. It is separate from host because Docker
// needs long to add it up.
func (s *Server) disk(w http.ResponseWriter, r *http.Request) {
	disk, err := s.node.Disk(r.Context())
	if err != nil {
		s.dockerError(w, "disk usage", err)
		return
	}
	writeJSON(w, http.StatusOK, disk)
}
