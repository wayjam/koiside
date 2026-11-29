package server

import (
	"log"
	"net/http"
	"strings"

	"koiside/pkg/device"
	"koiside/pkg/installer"
)

func (s *Server) renew(w http.ResponseWriter, r *http.Request) {
	if s.records == nil || (s.accounts == nil && (s.vault == nil || !s.vault.present.Load())) {
		http.Error(w, "renewal requires an account and install records", http.StatusServiceUnavailable)
		return
	}
	select {
	case s.renewing <- struct{}{}:
		defer func() { <-s.renewing }()
	default:
		http.Error(w, "a renewal is already running", http.StatusConflict)
		return
	}
	record, ok := s.records.Get(r.PathValue("bundle"))
	if !ok {
		http.Error(w, "install record not found", http.StatusNotFound)
		return
	}
	mux, err := device.Dial()
	if err != nil {
		renewError(w, err)
		return
	}
	devices, err := mux.List()
	_ = mux.Close()
	if err != nil {
		renewError(w, err)
		return
	}
	var selected device.Device
	for _, dev := range devices {
		if dev.UDID == r.PathValue("udid") {
			selected = dev
			if strings.EqualFold(dev.ConnectionType, "USB") {
				break
			}
		}
	}
	if selected.ID == 0 {
		http.Error(w, "device not connected", http.StatusNotFound)
		return
	}
	session, err := device.DialSession(nil, selected.ID, selected.UDID)
	if err != nil {
		renewError(w, err)
		return
	}
	apps, err := session.ListApps()
	_ = session.Close()
	if err != nil {
		renewError(w, err)
		return
	}
	for _, app := range apps {
		if app.BundleID == record.InstalledID && app.TeamID == record.TeamID {
			accounts, err := s.renewalAccount(r.Context(), record.TeamID)
			if err != nil {
				renewError(w, err)
				return
			}
			result, err := installer.RefreshProfiles(r.Context(), selected, nil, accounts, record, s.records, nil)
			if err != nil {
				renewError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, result)
			return
		}
	}
	http.Error(w, "installed app does not match the install record", http.StatusConflict)
}

func renewError(w http.ResponseWriter, err error) {
	log.Printf("renewal failed: %v", err)
	http.Error(w, "renewal failed; see server logs", http.StatusBadGateway)
}
