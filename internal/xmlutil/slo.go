package xmlutil

import (
	"encoding/xml"
	"fmt"
)

// LogoutRequest represents a SAML LogoutRequest used for CAS SLO.
type LogoutRequest struct {
	XMLName      xml.Name `xml:"samlp:LogoutRequest"`
	SessionIndex string   `xml:"samlp:SessionIndex"`
}

// BuildLogoutRequestXML creates a SAML LogoutRequest XML body.
func BuildLogoutRequestXML(sessionIndex string) ([]byte, error) {
	req := &LogoutRequest{SessionIndex: sessionIndex}
	out, err := xml.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal logout request: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}

// ParseLogoutRequest parses a SAML LogoutRequest from a POST body.
func ParseLogoutRequest(body []byte) (sessionIndex string, err error) {
	req := &LogoutRequest{}
	if err := xml.Unmarshal(body, req); err != nil {
		return "", fmt.Errorf("parse logout request: %w", err)
	}
	return req.SessionIndex, nil
}
