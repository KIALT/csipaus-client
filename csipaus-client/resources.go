package csipaus

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

var ErrDERLinkMissing = errors.New("DER resource link missing")
var ErrDERResourceMissing = errors.New("DER resource missing")
var ErrMirrorUsagePointLocationMissing = errors.New("MirrorUsagePoint creation response missing Location header")
var ErrMirrorUsagePointHrefMissing = errors.New("MirrorUsagePoint href missing")

type DERResourceType string

const (
	DERResourceCapability   DERResourceType = "capability"
	DERResourceSettings     DERResourceType = "settings"
	DERResourceStatus       DERResourceType = "status"
	DERResourceAvailability DERResourceType = "availability"
)

type DERResourceReportOptions struct {
	DER          *models.DER
	Capability   *models.DERCapability
	Settings     *models.DERSettings
	Status       *models.DERStatus
	Availability *models.DERAvailability
}

type DERResourceReportResult struct {
	Reported []DERResourceType
	Errors   []DERResourceReportError
}

type DERResourceReportError struct {
	Resource DERResourceType
	Err      error
}

func EnsureEndDevice(ctx context.Context, client *Client, endDeviceListHref string) (models.EndDevice, error) {
	edevList, err := getEndDeviceListAll(ctx, client, endDeviceListHref)
	if err != nil {
		return models.EndDevice{}, err
	}
	if edev, ok := selectEndDevice(edevList.EndDevices, client.LFDI); ok {
		return edev, nil
	}
	return RegisterEndDevice(ctx, client, endDeviceListHref)
}

func RegisterEndDevice(ctx context.Context, client *Client, endDeviceListHref string) (models.EndDevice, error) {
	endDevice := models.NewEndDevice(client.LFDI, client.SFDI, time.Now(), true)
	resp, err := client.PostXML(ctx, endDeviceListHref, endDevice, nil)
	if err != nil {
		return models.EndDevice{}, err
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return models.EndDevice{}, errors.New("EndDevice registration response missing Location header")
	}
	var created models.EndDevice
	if err := client.GetXML(ctx, location, &created); err != nil {
		return models.EndDevice{}, fmt.Errorf("GET registered EndDevice %s: %w", location, err)
	}
	return created, nil
}

func PutConnectionPoint(ctx context.Context, client *Client, href string, connectionPointID string) error {
	if strings.TrimSpace(connectionPointID) == "" {
		return errors.New("connectionPointID is required")
	}
	_, err := client.PutXML(ctx, href, models.NewConnectionPoint(connectionPointID), nil)
	return err
}

func PutDERCapability(ctx context.Context, client *Client, der models.DER, capability models.DERCapability) error {
	return putDERResource(ctx, client, der.DERCapabilityLink.Href, capability)
}

func PutDERSettings(ctx context.Context, client *Client, der models.DER, settings models.DERSettings) error {
	return putDERResource(ctx, client, der.DERSettingsLink.Href, settings)
}

func PutDERStatus(ctx context.Context, client *Client, der models.DER, status models.DERStatus) error {
	return putDERResource(ctx, client, der.DERStatusLink.Href, status)
}

func PutDERAvailability(ctx context.Context, client *Client, der models.DER, availability models.DERAvailability) error {
	return putDERResource(ctx, client, der.DERAvailabilityLink.Href, availability)
}

func ReportStateDERResources(ctx context.Context, client *Client, state *State, opts DERResourceReportOptions) (DERResourceReportResult, error) {
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	if opts.DER != nil {
		value := *opts.DER
		state.DER = &value
	}
	if opts.Capability != nil {
		value := *opts.Capability
		state.DERCapability = &value
	}
	if opts.Settings != nil {
		value := *opts.Settings
		state.DERSettings = &value
	}
	if opts.Status != nil {
		value := *opts.Status
		state.DERStatus = &value
	}
	if opts.Availability != nil {
		value := *opts.Availability
		state.DERAvailability = &value
	}

	result := DERResourceReportResult{}
	if state.DER == nil {
		if state.DERCapability != nil || state.DERSettings != nil || state.DERStatus != nil || state.DERAvailability != nil {
			err := DERResourceReportError{Resource: "", Err: ErrDERResourceMissing}
			result.Errors = append(result.Errors, err)
			return result, err.Err
		}
		return result, nil
	}
	der := *state.DER
	report := func(resource DERResourceType, fn func() error) {
		if err := fn(); err != nil {
			result.Errors = append(result.Errors, DERResourceReportError{Resource: resource, Err: err})
			return
		}
		result.Reported = append(result.Reported, resource)
	}
	if state.DERCapability != nil {
		report(DERResourceCapability, func() error { return PutDERCapability(ctx, client, der, *state.DERCapability) })
	}
	if state.DERSettings != nil {
		report(DERResourceSettings, func() error { return PutDERSettings(ctx, client, der, *state.DERSettings) })
	}
	if state.DERStatus != nil {
		report(DERResourceStatus, func() error { return PutDERStatus(ctx, client, der, *state.DERStatus) })
	}
	if state.DERAvailability != nil {
		report(DERResourceAvailability, func() error { return PutDERAvailability(ctx, client, der, *state.DERAvailability) })
	}
	if len(result.Errors) == 0 {
		return result, nil
	}
	errs := make([]error, 0, len(result.Errors))
	for _, item := range result.Errors {
		errs = append(errs, item.Err)
	}
	return result, errors.Join(errs...)
}

func putDERResource(ctx context.Context, client *Client, href string, body any) error {
	if strings.TrimSpace(href) == "" {
		return fmt.Errorf("%w: %s", ErrDERLinkMissing, reflect.TypeOf(body).Name())
	}
	_, err := client.PutXML(ctx, href, body, nil)
	return err
}

func CreateMirrorUsagePoint(ctx context.Context, client *Client, mirrorUsagePointListHref string, mup models.MirrorUsagePoint) (models.MirrorUsagePoint, error) {
	if strings.TrimSpace(mirrorUsagePointListHref) == "" {
		return models.MirrorUsagePoint{}, ErrMirrorUsagePointHrefMissing
	}
	resp, err := client.PostXML(ctx, mirrorUsagePointListHref, mup, nil)
	if err != nil {
		return models.MirrorUsagePoint{}, err
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return models.MirrorUsagePoint{}, ErrMirrorUsagePointLocationMissing
	}
	var created models.MirrorUsagePoint
	if err := client.GetXML(ctx, location, &created); err != nil {
		return models.MirrorUsagePoint{}, fmt.Errorf("GET created MirrorUsagePoint %s: %w", location, err)
	}
	if created.Href == "" {
		created.Href = location
	}
	return created, nil
}

func PostMirrorMeterReading(ctx context.Context, client *Client, mupHref string, reading models.MirrorMeterReading) error {
	if strings.TrimSpace(mupHref) == "" {
		return ErrMirrorUsagePointHrefMissing
	}
	_, err := client.PostXML(ctx, mupHref, models.MirrorMeterReadingDocument{MirrorMeterReading: reading}, nil)
	return err
}
