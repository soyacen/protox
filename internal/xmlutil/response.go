package xmlutil

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// ServiceResponse represents a parsed CAS XML response.
type ServiceResponse struct {
	Success *AuthenticationSuccess
	Failure *AuthenticationFailure
}

// AuthenticationSuccess represents a successful CAS authentication response.
type AuthenticationSuccess struct {
	User   string
	Proxy  []string
	PGTIOU string
}

// AuthenticationFailure represents a failed CAS authentication response.
type AuthenticationFailure struct {
	Code    string
	Message string
}

const casNS = `xmlns:cas="http://www.yale.edu/tp/cas"`

// ServiceValidateSuccessXML returns CAS 2.0/3.0 success XML.
func ServiceValidateSuccessXML(username string, proxies []string) ([]byte, error) {
	var proxyXML strings.Builder
	if len(proxies) > 0 {
		proxyXML.WriteString("<cas:proxies>")
		for _, p := range proxies {
			proxyXML.WriteString("<cas:proxy>")
			proxyXML.WriteString(xmlEscape(p))
			proxyXML.WriteString("</cas:proxy>")
		}
		proxyXML.WriteString("</cas:proxies>")
	}

	xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse %s>
  <cas:authenticationSuccess>
    <cas:user>%s</cas:user>
    %s
  </cas:authenticationSuccess>
</cas:serviceResponse>`, casNS, xmlEscape(username), proxyXML.String())

	return []byte(xml), nil
}

// ServiceValidateFailureXML returns CAS 2.0/3.0 failure XML.
func ServiceValidateFailureXML(code, msg string) ([]byte, error) {
	xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse %s>
  <cas:authenticationFailure code="%s">%s</cas:authenticationFailure>
</cas:serviceResponse>`, casNS, xmlEscape(code), xmlEscape(msg))

	return []byte(xml), nil
}

// ProxySuccessXML returns CAS proxy success XML.
func ProxySuccessXML(username, pt string) ([]byte, error) {
	xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<cas:serviceResponse %s>
  <cas:authenticationSuccess>
    <cas:user>%s</cas:user>
    <cas:proxyGrantingTicket>%s</cas:proxyGrantingTicket>
  </cas:authenticationSuccess>
</cas:serviceResponse>`, casNS, xmlEscape(username), xmlEscape(pt))

	return []byte(xml), nil
}

// ProxyFailureXML returns CAS proxy failure XML.
func ProxyFailureXML(code, msg string) ([]byte, error) {
	return ServiceValidateFailureXML(code, msg)
}

// ParseServiceValidateResponse parses a CAS serviceValidate XML response.
// Handles both namespaced (cas:) and non-namespaced formats.
func ParseServiceValidateResponse(data []byte) (*ServiceResponse, error) {
	// Normalize: strip cas: prefixes so encoding/xml can parse with simple struct tags
	normalized := strings.ReplaceAll(string(data), "<cas:", "<")
	normalized = strings.ReplaceAll(normalized, "</cas:", "</")

	// Use a simple struct for parsing (no namespace prefixes)
	type xmlFailure struct {
		XMLName xml.Name `xml:"authenticationFailure"`
		Code    string   `xml:"code,attr"`
		Message string   `xml:",chardata"`
	}
	type xmlUser struct {
		XMLName xml.Name `xml:"user"`
		Value   string   `xml:",chardata"`
	}
	type xmlSuccess struct {
		XMLName xml.Name `xml:"authenticationSuccess"`
		User    xmlUser  `xml:"user"`
	}
	type xmlResponse struct {
		XMLName xml.Name    `xml:"serviceResponse"`
		Success *xmlSuccess `xml:"authenticationSuccess"`
		Failure *xmlFailure `xml:"authenticationFailure"`
	}

	resp := &xmlResponse{}
	if err := xml.Unmarshal([]byte(normalized), resp); err != nil {
		return nil, fmt.Errorf("parse CAS response: %w", err)
	}

	result := &ServiceResponse{}
	if resp.Success != nil {
		result.Success = &AuthenticationSuccess{
			User: strings.TrimSpace(resp.Success.User.Value),
		}
	}
	if resp.Failure != nil {
		result.Failure = &AuthenticationFailure{
			Code:    resp.Failure.Code,
			Message: strings.TrimSpace(resp.Failure.Message),
		}
	}
	return result, nil
}

func xmlEscape(s string) string {
	var buf strings.Builder
	xml.Escape(&buf, []byte(s))
	return buf.String()
}
