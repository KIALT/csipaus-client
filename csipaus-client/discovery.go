package csipaus

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

const defaultListPageLimit = 10

type DiscoveryOptions struct {
	RegisterEndDevice  bool
	PutConnectionPoint bool
	ConnectionPointID  string
	CacheDir           string
}

type functionSetAssignmentsCacheData struct {
	LFDI string
	Data []functionSetAssignmentsProgramData
}

type functionSetAssignmentsProgramData struct {
	FunctionSetAssignments models.FunctionSetAssignments
	Programs               []cachedDERProgramData
	ResponseSetList        *models.ResponseSetList
	ResponseLists          []cachedResponseListData
}

type cachedDERProgramData struct {
	Program        models.DERProgram
	DefaultControl *models.DefaultDERControl
	ControlList    *models.DERControlList
}

type cachedResponseListData struct {
	ResponseSet  models.ResponseSet
	ResponseList *models.ResponseList
}

func Discover(ctx context.Context, client *Client, deviceCapabilityHref string) (*State, error) {
	return DiscoverWithOptions(ctx, client, deviceCapabilityHref, DiscoveryOptions{RegisterEndDevice: true})
}

func DiscoverWithOptions(ctx context.Context, client *Client, deviceCapabilityHref string, opts DiscoveryOptions) (*State, error) {
	return DiscoverInto(ctx, client, deviceCapabilityHref, NewState(), opts)
}

func DiscoverInto(ctx context.Context, client *Client, deviceCapabilityHref string, state *State, opts DiscoveryOptions) (*State, error) {
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	snapshot := &State{}
	snapshot.ResetDiscoveryData()
	var dcap models.DeviceCapability
	if err := client.GetXML(ctx, deviceCapabilityHref, &dcap); err != nil {
		return nil, err
	}
	if dcap.EndDeviceListLink.Href == "" {
		return nil, errors.New("DeviceCapability missing EndDeviceListLink")
	}

	var sepTime *models.Time
	if dcap.TimeLink.Href != "" {
		var value models.Time
		if err := client.GetXML(ctx, dcap.TimeLink.Href, &value); err != nil {
			return nil, err
		}
		sepTime = &value
	}

	edev, err := discoverEndDevice(ctx, client, dcap.EndDeviceListLink.Href, opts.RegisterEndDevice)
	if err != nil {
		return nil, err
	}

	if opts.PutConnectionPoint && edev.ConnectionPointLink.Href != "" {
		if err := PutConnectionPoint(ctx, client, edev.ConnectionPointLink.Href, opts.ConnectionPointID); err != nil {
			return nil, err
		}
	}

	var registration *models.Registration
	if edev.RegistrationLink.Href != "" {
		var value models.Registration
		if err := client.GetXML(ctx, edev.RegistrationLink.Href, &value); err != nil {
			return nil, err
		}
		registration = &value
	}

	var derList *models.DERList
	var der *models.DER
	if edev.DERListLink.Href != "" {
		value, err := getDERListAll(ctx, client, edev.DERListLink.Href)
		if err != nil {
			return nil, err
		}
		if len(value.DERs) != 1 {
			return nil, fmt.Errorf("DERList %s returned %d DER resources, want exactly 1", edev.DERListLink.Href, len(value.DERs))
		}
		derList = &value
		derValue := value.DERs[0]
		der = &derValue
	}
	if edev.FunctionSetAssignmentsListLink.Href == "" {
		return nil, errors.New("EndDevice missing FunctionSetAssignmentsListLink")
	}

	fsaData, err := discoverFunctionSetAssignmentsData(ctx, client, edev.FunctionSetAssignmentsListLink.Href, opts)
	if err != nil {
		return nil, err
	}

	snapshot.DeviceCapability = dcap
	snapshot.EndDevice = edev
	snapshot.Time = sepTime
	snapshot.Registration = registration
	snapshot.DERList = derList
	snapshot.DER = der
	applyFunctionSetAssignmentsData(snapshot, fsaData)
	state.ApplyDiscoveryData(snapshot)
	state.ApplyDefaultControlRampRate()
	state.RecordResourceUpdate("discovery", "refreshed discovery data")
	return state, nil
}

func discoverFunctionSetAssignmentsData(ctx context.Context, client *Client, href string, opts DiscoveryOptions) ([]functionSetAssignmentsProgramData, error) {
	data, err := fetchFunctionSetAssignmentsData(ctx, client, href)
	if err == nil {
		if cache := functionSetAssignmentsCache(opts.CacheDir); cache != nil {
			_ = cache.Set(functionSetAssignmentsCacheData{LFDI: client.LFDI, Data: data})
		}
		return data, nil
	}
	if cache := functionSetAssignmentsCache(opts.CacheDir); cache != nil {
		if cached, ok, cacheErr := cache.Get(); cacheErr == nil && ok && strings.EqualFold(cached.LFDI, client.LFDI) {
			return cached.Data, nil
		}
	}
	return nil, err
}

func fetchFunctionSetAssignmentsData(ctx context.Context, client *Client, href string) ([]functionSetAssignmentsProgramData, error) {
	fsaList, err := getFunctionSetAssignmentsListAll(ctx, client, href)
	if err != nil {
		return nil, err
	}
	out := make([]functionSetAssignmentsProgramData, 0, len(fsaList.FunctionSetAssignments))
	for _, fsa := range fsaList.FunctionSetAssignments {
		item := functionSetAssignmentsProgramData{FunctionSetAssignments: fsa}
		if fsa.ResponseSetListLink.Href != "" {
			responseSetList, err := getResponseSetListAll(ctx, client, fsa.ResponseSetListLink.Href)
			if err != nil {
				return nil, err
			}
			item.ResponseSetList = &responseSetList
			for _, responseSet := range responseSetList.ResponseSets {
				responseData := cachedResponseListData{ResponseSet: responseSet}
				if responseSet.ResponseListLink.Href != "" {
					responseList, err := getResponseListAll(ctx, client, responseSet.ResponseListLink.Href)
					if err != nil {
						return nil, err
					}
					responseData.ResponseList = &responseList
				}
				item.ResponseLists = append(item.ResponseLists, responseData)
			}
		}
		if fsa.DERProgramListLink.Href == "" {
			out = append(out, item)
			continue
		}
		programList, err := getDERProgramListAll(ctx, client, fsa.DERProgramListLink.Href)
		if err != nil {
			return nil, err
		}
		for _, program := range programList.DERPrograms {
			programData := cachedDERProgramData{Program: program}
			if program.DefaultDERControlLink.Href != "" {
				var defaultControl models.DefaultDERControl
				ok, err := client.GetOptionalXML(ctx, program.DefaultDERControlLink.Href, &defaultControl)
				if err != nil {
					return nil, err
				}
				if ok {
					programData.DefaultControl = &defaultControl
				}
			}
			if program.DERControlListLink.Href != "" {
				controls, err := getDERControlListAll(ctx, client, program.DERControlListLink.Href)
				if err != nil {
					return nil, err
				}
				programData.ControlList = &controls
			}
			item.Programs = append(item.Programs, programData)
		}
		out = append(out, item)
	}
	return out, nil
}

func applyFunctionSetAssignmentsData(state *State, data []functionSetAssignmentsProgramData) {
	for _, fsaData := range data {
		state.FSAs = append(state.FSAs, fsaData.FunctionSetAssignments)
		if fsaData.ResponseSetList != nil {
			state.ResponseSetLists[functionSetAssignmentsKey(fsaData.FunctionSetAssignments)] = *fsaData.ResponseSetList
		}
		for _, responseData := range fsaData.ResponseLists {
			responseSet := responseData.ResponseSet
			state.ResponseSets = append(state.ResponseSets, responseSet)
			if responseData.ResponseList != nil {
				state.ResponseLists[responseSetKey(responseSet)] = *responseData.ResponseList
			}
		}
		for _, programData := range fsaData.Programs {
			program := programData.Program
			state.Programs = append(state.Programs, program)
			if programData.DefaultControl != nil {
				item := ProgramDefaultControl{Program: program, DefaultControl: *programData.DefaultControl}
				state.DefaultControls[program.MRID] = item
				state.Defaults = append(state.Defaults, item)
			}
			if programData.ControlList != nil {
				state.ControlLists[program.MRID] = *programData.ControlList
			}
		}
	}
}

func functionSetAssignmentsKey(fsa models.FunctionSetAssignments) string {
	if fsa.MRID != "" {
		return fsa.MRID
	}
	if fsa.Href != "" {
		return fsa.Href
	}
	return fsa.ResponseSetListLink.Href
}

func responseSetKey(responseSet models.ResponseSet) string {
	if responseSet.MRID != "" {
		return responseSet.MRID
	}
	if responseSet.Href != "" {
		return responseSet.Href
	}
	return responseSet.ResponseListLink.Href
}

func functionSetAssignmentsCache(cacheDir string) *JSONFileCache[functionSetAssignmentsCacheData] {
	if strings.TrimSpace(cacheDir) == "" {
		return nil
	}
	return NewNamedJSONFileCache[functionSetAssignmentsCacheData](cacheDir, "functionSetAssignmentsList")
}

func discoverEndDevice(ctx context.Context, client *Client, endDeviceListHref string, register bool) (models.EndDevice, error) {
	if register {
		return EnsureEndDevice(ctx, client, endDeviceListHref)
	}
	edevList, err := getEndDeviceListAll(ctx, client, endDeviceListHref)
	if err != nil {
		return models.EndDevice{}, err
	}
	edev, ok := selectEndDevice(edevList.EndDevices, client.LFDI)
	if !ok {
		return models.EndDevice{}, fmt.Errorf("enabled EndDevice for LFDI %q not found", client.LFDI)
	}
	return edev, nil
}

func selectEndDevice(endDevices []models.EndDevice, lfdi string) (models.EndDevice, bool) {
	for _, edev := range endDevices {
		if edev.Enabled && strings.EqualFold(edev.LFDI, lfdi) {
			return edev, true
		}
	}
	return models.EndDevice{}, false
}

func getEndDeviceListAll(ctx context.Context, client *Client, href string) (models.EndDeviceList, error) {
	return getListAll(ctx, client, href, func() models.EndDeviceList { return models.EndDeviceList{} }, func(dst *models.EndDeviceList, src models.EndDeviceList) int {
		dst.EndDevices = append(dst.EndDevices, src.EndDevices...)
		return len(dst.EndDevices)
	})
}

func getFunctionSetAssignmentsListAll(ctx context.Context, client *Client, href string) (models.FunctionSetAssignmentsList, error) {
	return getListAll(ctx, client, href, func() models.FunctionSetAssignmentsList { return models.FunctionSetAssignmentsList{} }, func(dst *models.FunctionSetAssignmentsList, src models.FunctionSetAssignmentsList) int {
		dst.FunctionSetAssignments = append(dst.FunctionSetAssignments, src.FunctionSetAssignments...)
		return len(dst.FunctionSetAssignments)
	})
}

func getDERProgramListAll(ctx context.Context, client *Client, href string) (models.DERProgramList, error) {
	return getListAll(ctx, client, href, func() models.DERProgramList { return models.DERProgramList{} }, func(dst *models.DERProgramList, src models.DERProgramList) int {
		dst.DERPrograms = append(dst.DERPrograms, src.DERPrograms...)
		return len(dst.DERPrograms)
	})
}

func getDERControlListAll(ctx context.Context, client *Client, href string) (models.DERControlList, error) {
	return getListAll(ctx, client, href, func() models.DERControlList { return models.DERControlList{} }, func(dst *models.DERControlList, src models.DERControlList) int {
		dst.DERControls = append(dst.DERControls, src.DERControls...)
		return len(dst.DERControls)
	})
}

func getResponseSetListAll(ctx context.Context, client *Client, href string) (models.ResponseSetList, error) {
	return getListAll(ctx, client, href, func() models.ResponseSetList { return models.ResponseSetList{} }, func(dst *models.ResponseSetList, src models.ResponseSetList) int {
		dst.ResponseSets = append(dst.ResponseSets, src.ResponseSets...)
		return len(dst.ResponseSets)
	})
}

func getResponseListAll(ctx context.Context, client *Client, href string) (models.ResponseList, error) {
	return getListAll(ctx, client, href, func() models.ResponseList { return models.ResponseList{} }, func(dst *models.ResponseList, src models.ResponseList) int {
		dst.Responses = append(dst.Responses, src.Responses...)
		dst.DERControlResponses = append(dst.DERControlResponses, src.DERControlResponses...)
		return len(dst.Responses) + len(dst.DERControlResponses)
	})
}

func getDERListAll(ctx context.Context, client *Client, href string) (models.DERList, error) {
	return getListAll(ctx, client, href, func() models.DERList { return models.DERList{} }, func(dst *models.DERList, src models.DERList) int {
		dst.DERs = append(dst.DERs, src.DERs...)
		return len(dst.DERs)
	})
}

type sepList interface {
	GetAll() int
	GetResults() int
}

func getListAll[T sepList](ctx context.Context, client *Client, href string, zero func() T, appendItems func(dst *T, src T) int) (T, error) {
	allResults := zero()
	totalItems := 0
	for {
		var page T
		if err := client.GetXML(ctx, pagedHref(href, totalItems, defaultListPageLimit), &page); err != nil {
			return allResults, err
		}
		if totalItems == 0 {
			allResults = page
			totalItems = listItemsLen(allResults)
		} else {
			totalItems = appendItems(&allResults, page)
		}
		if allResults.GetAll() == totalItems || page.GetResults() == 0 {
			if allResults.GetAll() > totalItems {
				return allResults, fmt.Errorf("list %s reports %d items but returned %d", href, allResults.GetAll(), totalItems)
			}
			return allResults, nil
		}
	}
}

func listItemsLen(list sepList) int {
	switch v := list.(type) {
	case models.EndDeviceList:
		return len(v.EndDevices)
	case models.FunctionSetAssignmentsList:
		return len(v.FunctionSetAssignments)
	case models.DERProgramList:
		return len(v.DERPrograms)
	case models.DERControlList:
		return len(v.DERControls)
	case models.DERList:
		return len(v.DERs)
	case models.ResponseSetList:
		return len(v.ResponseSets)
	case models.ResponseList:
		return len(v.Responses) + len(v.DERControlResponses)
	default:
		return 0
	}
}

func pagedHref(href string, start, limit int) string {
	parsed, err := url.Parse(href)
	if err != nil {
		return href
	}
	query := parsed.Query()
	query.Set("s", strconv.Itoa(start))
	query.Set("l", strconv.Itoa(limit))
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
