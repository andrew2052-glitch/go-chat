package protocol

import "slices"

type HelloPayload struct {
	SupportedVersions []int `json:"supported_versions"`
}

type WelcomePayload struct {
	ProtocolVersion int `json:"protocol_version"`
}

type UnsupportedVersionPayload struct {
	Message           string `json:"message"`
	SupportedVersions []int  `json:"supported_versions"`
}

func validateVersions(versions []int) error {
	if len(versions) == 0 {
		return &ValidationError{Field: "supported_versions", Code: CodeRequired}
	}
	for _, v := range versions {
		if v <= 0 {
			return &ValidationError{Field: "supported_versions", Code: CodeInvalidVersion}
		}
	}
	return nil
}

func (p HelloPayload) Validate() error {
	return validateVersions(p.SupportedVersions)
}

func (p WelcomePayload) Validate() error {
	if p.ProtocolVersion <= 0 {
		return &ValidationError{Field: "protocol_version", Code: CodeInvalidVersion}
	}
	return nil
}

func (p UnsupportedVersionPayload) Validate() error {
	if err := required("message", p.Message); err != nil {
		return err
	}
	return validateVersions(p.SupportedVersions)
}

// negotiateVersion returns the highest shared positive version, regardless of order.
func negotiateVersion(client, server []int) (int, bool) {
	best := 0
	for _, v := range server {
		if v > best && slices.Contains(client, v) {
			best = v
		}
	}
	return best, best != 0
}

// ReplyToHello returns a protocol reply for valid offers, including incompatible ones.
// Malformed commands return a decoding or validation error.
func ReplyToHello(cmd Envelope) (Envelope, error) {
	offer, err := Hello.Decode(cmd)
	if err != nil {
		return Envelope{}, err
	}
	supported := []int{1}
	version, ok := negotiateVersion(offer.SupportedVersions, supported)
	if !ok {
		return UnsupportedVersion.New(cmd.RequestID, UnsupportedVersionPayload{
			Message:           "Нет совместимой версии протокола",
			SupportedVersions: supported,
		})
	}
	return Welcome.New(cmd.RequestID, WelcomePayload{ProtocolVersion: version})
}
