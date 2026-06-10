package csipaus

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

const (
	defaultMirrorUsagePointPostRateSeconds = 300
	mirrorMeterReadingBufferLimit          = 1000

	DefaultSiteMirrorUsagePointReporterName = "site"
	DefaultDERMirrorUsagePointReporterName  = "der"
	defaultRealPowerReadingDescription      = "Average Real Power (W)"
)

var ErrMirrorUsagePointReporterConflict = errors.New("mirror usage point reporter identity conflict")

type MirrorUsagePointConfig struct {
	MRID                string
	Description         string
	RoleFlags           models.RoleFlagsType
	ServiceCategoryKind string
	Status              string
	DeviceLFDI          string
	Readings            []MirrorReadingDefinition
}

type MirrorReadingDefinition struct {
	Key         string
	MRID        string
	Description string
	ReadingType models.ReadingType
}

type TelemetrySample struct {
	Time   time.Time          `json:"time"`
	Values map[string]float64 `json:"values"`
}

type MirrorUsagePointReporter struct {
	config       MirrorUsagePointConfig
	mup          *models.MirrorUsagePoint
	samples      []TelemetrySample
	buffer       []models.MirrorMeterReading
	needsRebuild bool
}

type MirrorUsagePointReporterSnapshot struct {
	Identity         MirrorUsagePointReporterIdentity
	MirrorUsagePoint *models.MirrorUsagePoint
	Samples          []TelemetrySample
	Buffer           []models.MirrorMeterReading
	NeedsRebuild     bool
}

type MirrorUsagePointReporterIdentity struct {
	MRID                string
	Description         string
	RoleFlags           models.RoleFlagsType
	ServiceCategoryKind string
	Status              string
	DeviceLFDI          string
	Readings            []MirrorReadingDefinition
}

func NewSiteMirrorUsagePointConfig(mrid string, deviceLFDI string, readings []MirrorReadingDefinition) MirrorUsagePointConfig {
	return MirrorUsagePointConfig{
		MRID:                mrid,
		Description:         "Site Measurement",
		RoleFlags:           models.RoleFlagsIsMirror | models.RoleFlagsIsPremisesAggregationPoint,
		ServiceCategoryKind: "0",
		Status:              "1",
		DeviceLFDI:          deviceLFDI,
		Readings:            readings,
	}
}

func NewDERMirrorUsagePointConfig(mrid string, deviceLFDI string, readings []MirrorReadingDefinition) MirrorUsagePointConfig {
	return MirrorUsagePointConfig{
		MRID:                mrid,
		Description:         "DER Measurement",
		RoleFlags:           models.RoleFlagsIsMirror | models.RoleFlagsIsDER | models.RoleFlagsIsSubmeter,
		ServiceCategoryKind: "0",
		Status:              "1",
		DeviceLFDI:          deviceLFDI,
		Readings:            readings,
	}
}

func DefaultRealPowerMirrorReadingDefinition(roleFlags models.RoleFlagsType, pen string, flowDirection string) (MirrorReadingDefinition, error) {
	return DefaultMirrorReadingDefinition("realPower", defaultRealPowerReadingDescription, roleFlags, pen, flowDirection, "38")
}

func DefaultMirrorReadingDefinition(key string, description string, roleFlags models.RoleFlagsType, pen string, flowDirection string, uom string) (MirrorReadingDefinition, error) {
	mrid, err := GenerateMeterReadingMRID(description, roleFlags, pen)
	if err != nil {
		return MirrorReadingDefinition{}, err
	}
	return MirrorReadingDefinition{
		Key:         key,
		MRID:        mrid,
		Description: description,
		ReadingType: models.ReadingType{
			Commodity:            "1",
			Kind:                 "37",
			DataQualifier:        "2",
			FlowDirection:        flowDirection,
			Phase:                "0",
			PowerOfTenMultiplier: 0,
			UOM:                  uom,
		},
	}, nil
}

func DefaultSiteMirrorReadingDefinitions(pen string) ([]MirrorReadingDefinition, error) {
	roleFlags := models.RoleFlagsIsMirror | models.RoleFlagsIsPremisesAggregationPoint
	return defaultMirrorReadingDefinitions(roleFlags, pen, "1", []defaultMirrorReadingSpec{
		{key: "realPower", description: "Site Avg Real Power (W) - Net", uom: "38"},
		{key: "reactivePower", description: "Site Avg Reactive Power (VAR)", uom: "63"},
		{key: "voltage", description: "Site Average Voltage (V)", uom: "29"},
		{key: "frequency", description: "Site Average Frequency (Hz)", uom: "33"},
	})
}

func DefaultDERMirrorReadingDefinitions(pen string) ([]MirrorReadingDefinition, error) {
	roleFlags := models.RoleFlagsIsMirror | models.RoleFlagsIsDER | models.RoleFlagsIsSubmeter
	return defaultMirrorReadingDefinitions(roleFlags, pen, "19", []defaultMirrorReadingSpec{
		{key: "realPower", description: "DER Average Real Power (W) - Net", uom: "38"},
		{key: "reactivePower", description: "DER Avg Reactive Power (VAR)", uom: "63"},
		{key: "apparentPower", description: "DER Average Apparent Power (VA)", uom: "61"},
		{key: "voltage", description: "DER Average Voltage (V)", uom: "29"},
		{key: "frequency", description: "DER Average Frequency (Hz)", uom: "33"},
	})
}

func ConfigureDefaultMirrorUsagePointReporters(state *State, lfdi string, pen string) error {
	if state == nil {
		return ErrStateMissing
	}
	state.EnsureRuntimeState()
	siteRoleFlags := models.RoleFlagsIsMirror | models.RoleFlagsIsPremisesAggregationPoint
	derRoleFlags := models.RoleFlagsIsMirror | models.RoleFlagsIsDER | models.RoleFlagsIsSubmeter
	siteMRID, err := GenerateUsagePointMRID(lfdi, siteRoleFlags, pen)
	if err != nil {
		return err
	}
	derMRID, err := GenerateUsagePointMRID(lfdi, derRoleFlags, pen)
	if err != nil {
		return err
	}
	siteReadings, err := DefaultSiteMirrorReadingDefinitions(pen)
	if err != nil {
		return err
	}
	derReadings, err := DefaultDERMirrorReadingDefinitions(pen)
	if err != nil {
		return err
	}
	deviceLFDI := normalizeMRIDLFDI(lfdi)
	siteReporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig(siteMRID, deviceLFDI, siteReadings))
	derReporter := NewMirrorUsagePointReporter(NewDERMirrorUsagePointConfig(derMRID, deviceLFDI, derReadings))
	if err := configureDefaultMirrorUsagePointReporter(state, DefaultSiteMirrorUsagePointReporterName, siteReporter); err != nil {
		return err
	}
	return configureDefaultMirrorUsagePointReporter(state, DefaultDERMirrorUsagePointReporterName, derReporter)
}

type defaultMirrorReadingSpec struct {
	key         string
	description string
	uom         string
}

func defaultMirrorReadingDefinitions(roleFlags models.RoleFlagsType, pen string, flowDirection string, specs []defaultMirrorReadingSpec) ([]MirrorReadingDefinition, error) {
	definitions := make([]MirrorReadingDefinition, 0, len(specs))
	for _, spec := range specs {
		definition, err := DefaultMirrorReadingDefinition(spec.key, spec.description, roleFlags, pen, flowDirection, spec.uom)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, definition)
	}
	return definitions, nil
}

func (c *Client) ConfigureDefaultMirrorUsagePointReporters(state *State) error {
	if c == nil {
		return ErrClientMissing
	}
	return ConfigureDefaultMirrorUsagePointReporters(state, c.LFDI, c.PEN)
}

func configureDefaultMirrorUsagePointReporter(state *State, name string, reporter *MirrorUsagePointReporter) error {
	existing := state.MirrorUsagePointReporters[name]
	if existing == nil {
		state.MirrorUsagePointReporters[name] = reporter
		return nil
	}
	if reflect.DeepEqual(existing.Identity(), reporter.Identity()) {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrMirrorUsagePointReporterConflict, name)
}

func NewMirrorUsagePointReporter(config MirrorUsagePointConfig) *MirrorUsagePointReporter {
	return &MirrorUsagePointReporter{config: config, needsRebuild: true}
}

func (r *MirrorUsagePointReporter) MirrorUsagePointDefinition() models.MirrorUsagePoint {
	definitions := make([]models.MirrorMeterReading, 0, len(r.config.Readings))
	for _, definition := range r.config.Readings {
		readingType := definition.ReadingType
		definitions = append(definitions, models.MirrorMeterReading{
			MRID:        definition.MRID,
			Description: definition.Description,
			ReadingType: &readingType,
		})
	}
	return models.MirrorUsagePoint{
		MRID:                r.config.MRID,
		Description:         r.config.Description,
		RoleFlags:           r.config.RoleFlags,
		ServiceCategoryKind: models.ServiceKind(r.config.ServiceCategoryKind),
		Status:              models.UsagePointBaseStatus(r.config.Status),
		DeviceLFDI:          r.config.DeviceLFDI,
		MirrorMeterReadings: definitions,
	}
}

func (r *MirrorUsagePointReporter) SetMirrorUsagePoint(mup models.MirrorUsagePoint) {
	r.mup = &mup
	r.needsRebuild = false
}

func (r *MirrorUsagePointReporter) MarkNeedsRebuild() {
	if r == nil {
		return
	}
	r.needsRebuild = true
}

func (r *MirrorUsagePointReporter) NeedsRebuild() bool {
	return r.needsRebuild || r.mup == nil || r.mup.Href == ""
}

func (r *MirrorUsagePointReporter) AddSample(sample TelemetrySample) {
	r.samples = append(r.samples, sample)
}

func (r *MirrorUsagePointReporter) Snapshot() MirrorUsagePointReporterSnapshot {
	if r == nil {
		return MirrorUsagePointReporterSnapshot{}
	}
	return MirrorUsagePointReporterSnapshot{
		Identity:         r.Identity(),
		MirrorUsagePoint: cloneMirrorUsagePoint(r.mup),
		Samples:          cloneTelemetrySamples(r.samples),
		Buffer:           cloneMirrorMeterReadings(r.buffer),
		NeedsRebuild:     r.needsRebuild,
	}
}

func (r *MirrorUsagePointReporter) Identity() MirrorUsagePointReporterIdentity {
	if r == nil {
		return MirrorUsagePointReporterIdentity{}
	}
	return MirrorUsagePointReporterIdentity{
		MRID:                r.config.MRID,
		Description:         r.config.Description,
		RoleFlags:           r.config.RoleFlags,
		ServiceCategoryKind: r.config.ServiceCategoryKind,
		Status:              r.config.Status,
		DeviceLFDI:          r.config.DeviceLFDI,
		Readings:            cloneMirrorReadingDefinitions(r.config.Readings),
	}
}

func (r *MirrorUsagePointReporter) Restore(snapshot MirrorUsagePointReporterSnapshot) bool {
	if r == nil {
		return false
	}
	identity := r.Identity()
	exactIdentity := reflect.DeepEqual(snapshot.Identity, identity)
	if !exactIdentity && !compatibleMirrorUsagePointReporterIdentity(snapshot.Identity, identity) {
		return false
	}
	r.mup = cloneMirrorUsagePoint(snapshot.MirrorUsagePoint)
	r.samples = cloneTelemetrySamples(snapshot.Samples)
	r.buffer = cloneMirrorMeterReadings(snapshot.Buffer)
	if len(r.buffer) > mirrorMeterReadingBufferLimit {
		r.buffer = append([]models.MirrorMeterReading{}, r.buffer[len(r.buffer)-mirrorMeterReadingBufferLimit:]...)
	}
	r.needsRebuild = snapshot.NeedsRebuild
	if !exactIdentity {
		r.needsRebuild = true
	}
	return true
}

func compatibleMirrorUsagePointReporterIdentity(previous MirrorUsagePointReporterIdentity, current MirrorUsagePointReporterIdentity) bool {
	if previous.MRID != current.MRID ||
		previous.Description != current.Description ||
		previous.RoleFlags != current.RoleFlags ||
		previous.ServiceCategoryKind != current.ServiceCategoryKind ||
		previous.Status != current.Status ||
		previous.DeviceLFDI != current.DeviceLFDI {
		return false
	}
	currentKeys := map[string]struct{}{}
	for _, reading := range current.Readings {
		if reading.Key != "" {
			currentKeys[reading.Key] = struct{}{}
		}
	}
	for _, reading := range previous.Readings {
		if reading.Key == "" {
			return false
		}
		if _, ok := currentKeys[reading.Key]; !ok {
			return false
		}
	}
	return true
}

func (r *MirrorUsagePointReporter) FlushCompleted(ctx context.Context, client *Client, now time.Time) (int, error) {
	if r.NeedsRebuild() {
		return 0, ErrMirrorUsagePointHrefMissing
	}
	postRate := r.mup.PostRate
	if postRate <= 0 {
		postRate = defaultMirrorUsagePointPostRateSeconds
	}
	currentStart := utcIntervalStart(now, postRate)
	readings := append([]models.MirrorMeterReading{}, r.buffer...)
	r.buffer = nil
	generated, remaining := r.readingsForCompletedIntervals(currentStart, postRate)
	r.samples = remaining
	readings = append(readings, generated...)
	for i, reading := range readings {
		if err := PostMirrorMeterReading(ctx, client, r.mup.Href, reading); err != nil {
			r.bufferReadings(readings[i:]...)
			r.needsRebuild = true
			return i, err
		}
	}
	return len(readings), nil
}

func (r *MirrorUsagePointReporter) bufferReadings(readings ...models.MirrorMeterReading) {
	if len(readings) == 0 {
		return
	}
	r.buffer = append(r.buffer, readings...)
	if len(r.buffer) > mirrorMeterReadingBufferLimit {
		r.buffer = append([]models.MirrorMeterReading{}, r.buffer[len(r.buffer)-mirrorMeterReadingBufferLimit:]...)
	}
}

func (r *MirrorUsagePointReporter) readingsForCompletedIntervals(currentStart time.Time, postRate int) ([]models.MirrorMeterReading, []TelemetrySample) {
	buckets := map[int64][]TelemetrySample{}
	remaining := make([]TelemetrySample, 0)
	for _, sample := range r.samples {
		if !sample.Time.Before(currentStart) {
			remaining = append(remaining, sample)
			continue
		}
		start := utcIntervalStart(sample.Time, postRate)
		buckets[start.Unix()] = append(buckets[start.Unix()], sample)
	}
	starts := make([]int64, 0, len(buckets))
	for start := range buckets {
		starts = append(starts, start)
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i] < starts[j] })
	readings := make([]models.MirrorMeterReading, 0)
	for _, startUnix := range starts {
		start := time.Unix(startUnix, 0).UTC()
		end := start.Add(time.Duration(postRate) * time.Second)
		for _, definition := range r.config.Readings {
			value, ok := averageValue(buckets[startUnix], definition.Key)
			if !ok {
				continue
			}
			scaled, multiplier, err := scaleReadingValueToInt16(value)
			if err != nil {
				continue
			}
			readingType := definition.ReadingType
			readingType.PowerOfTenMultiplier = multiplier
			readings = append(readings, models.MirrorMeterReading{
				MRID:           definition.MRID,
				Description:    definition.Description,
				LastUpdateTime: &start,
				NextUpdateTime: &end,
				Reading: &models.Reading{
					TimePeriod: &models.DateTimeInterval{Start: start, Duration: postRate},
					Value:      scaled,
				},
				ReadingType: &readingType,
			})
		}
	}
	return readings, remaining
}

func utcIntervalStart(value time.Time, seconds int) time.Time {
	unix := value.UTC().Unix()
	return time.Unix(unix-(unix%int64(seconds)), 0).UTC()
}

func averageValue(samples []TelemetrySample, key string) (float64, bool) {
	var total float64
	var count int
	for _, sample := range samples {
		value, ok := sample.Values[key]
		if !ok || !isFinite(value) {
			continue
		}
		total += value
		count++
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}

func scaleReadingValueToInt16(value float64) (int, int, error) {
	if !isFinite(value) {
		return 0, 0, errors.New("reading value must be finite")
	}
	multiplier := 0
	scaled := math.Round(value)
	for scaled < -32768 || scaled > 32767 {
		multiplier++
		scaled = math.Round(value / math.Pow10(multiplier))
	}
	return int(scaled), multiplier, nil
}

func (s *State) SyncMirrorUsagePointList(list models.MirrorUsagePointList) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.MirrorUsagePointList = &list
	for _, reporter := range s.MirrorUsagePointReporters {
		if reporter == nil {
			continue
		}
		mup, ok := findMirrorUsagePointForReporter(list.MirrorUsagePoints, reporter)
		if ok {
			reporter.SetMirrorUsagePoint(mup)
			continue
		}
		if reporter.mup != nil {
			reporter.MarkNeedsRebuild()
		}
	}
}

func findMirrorUsagePointForReporter(values []models.MirrorUsagePoint, reporter *MirrorUsagePointReporter) (models.MirrorUsagePoint, bool) {
	if reporter == nil {
		return models.MirrorUsagePoint{}, false
	}
	identity := reporter.Identity()
	for _, value := range values {
		if value.MRID != identity.MRID {
			continue
		}
		if value.DeviceLFDI != "" && identity.DeviceLFDI != "" && value.DeviceLFDI != identity.DeviceLFDI {
			continue
		}
		if value.RoleFlags != 0 && value.RoleFlags != identity.RoleFlags {
			continue
		}
		return value, true
	}
	return models.MirrorUsagePoint{}, false
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func cloneMirrorUsagePoint(value *models.MirrorUsagePoint) *models.MirrorUsagePoint {
	if value == nil {
		return nil
	}
	out := *value
	out.MirrorMeterReadings = cloneMirrorMeterReadings(value.MirrorMeterReadings)
	return &out
}

func cloneTelemetrySamples(values []TelemetrySample) []TelemetrySample {
	out := make([]TelemetrySample, len(values))
	for i, sample := range values {
		out[i] = TelemetrySample{Time: sample.Time, Values: map[string]float64{}}
		for key, value := range sample.Values {
			out[i].Values[key] = value
		}
	}
	return out
}

func cloneMirrorReadingDefinitions(values []MirrorReadingDefinition) []MirrorReadingDefinition {
	out := make([]MirrorReadingDefinition, len(values))
	for i, value := range values {
		out[i] = value
		if value.ReadingType.IntervalLength != nil {
			v := *value.ReadingType.IntervalLength
			out[i].ReadingType.IntervalLength = &v
		}
	}
	return out
}

func cloneMirrorMeterReadings(values []models.MirrorMeterReading) []models.MirrorMeterReading {
	out := make([]models.MirrorMeterReading, len(values))
	for i, value := range values {
		out[i] = cloneMirrorMeterReading(value)
	}
	return out
}

func cloneMirrorMeterReading(value models.MirrorMeterReading) models.MirrorMeterReading {
	out := value
	if value.LastUpdateTime != nil {
		v := *value.LastUpdateTime
		out.LastUpdateTime = &v
	}
	if value.NextUpdateTime != nil {
		v := *value.NextUpdateTime
		out.NextUpdateTime = &v
	}
	if value.Reading != nil {
		v := *value.Reading
		if value.Reading.TimePeriod != nil {
			tp := *value.Reading.TimePeriod
			v.TimePeriod = &tp
		}
		if value.Reading.QualityFlags != nil {
			q := *value.Reading.QualityFlags
			v.QualityFlags = &q
		}
		out.Reading = &v
	}
	if value.ReadingType != nil {
		v := *value.ReadingType
		out.ReadingType = &v
	}
	return out
}
