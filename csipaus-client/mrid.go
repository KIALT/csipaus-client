package csipaus

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

var (
	ErrPENMissing  = errors.New("csipaus PEN missing")
	ErrLFDIMissing = errors.New("csipaus LFDI missing")
)

func NormalizePEN(pen string) string {
	pen = strings.TrimSpace(pen)
	if pen == "" {
		return ""
	}
	if len(pen) >= 8 {
		return pen
	}
	return strings.Repeat("0", 8-len(pen)) + pen
}

func GenerateUsagePointMRID(lfdi string, roleFlags models.RoleFlagsType, pen string) (string, error) {
	lfdi = normalizeMRIDLFDI(lfdi)
	if len(lfdi) < 22 {
		return "", ErrLFDIMissing
	}
	pen = NormalizePEN(pen)
	if pen == "" {
		return "", ErrPENMissing
	}
	return fmt.Sprintf("%s%02X%s", lfdi[:22], uint16(roleFlags), pen), nil
}

func GenerateMeterReadingMRID(description string, roleFlags models.RoleFlagsType, pen string) (string, error) {
	description = strings.TrimSpace(description)
	if description == "" {
		return "", errors.New("meter reading description missing")
	}
	pen = NormalizePEN(pen)
	if pen == "" {
		return "", ErrPENMissing
	}
	sum := sha256.Sum256([]byte(description))
	prefix := strings.ToUpper(hex.EncodeToString(sum[:]))[:22]
	return fmt.Sprintf("%s%02X%s", prefix, uint16(roleFlags), pen), nil
}

func (c *Client) GenerateUsagePointMRID(lfdi string, roleFlags models.RoleFlagsType) (string, error) {
	if c == nil {
		return GenerateUsagePointMRID(lfdi, roleFlags, "")
	}
	return GenerateUsagePointMRID(lfdi, roleFlags, c.PEN)
}

func (c *Client) GenerateMeterReadingMRID(description string, roleFlags models.RoleFlagsType) (string, error) {
	if c == nil {
		return GenerateMeterReadingMRID(description, roleFlags, "")
	}
	return GenerateMeterReadingMRID(description, roleFlags, c.PEN)
}

func normalizeMRIDLFDI(lfdi string) string {
	lfdi = strings.ToUpper(strings.TrimSpace(lfdi))
	lfdi = strings.ReplaceAll(lfdi, "-", "")
	return lfdi
}
