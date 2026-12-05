package maxmind

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Loyalsoldier/geoip/lib"
)

const (
	TypeIPInfoLiteASNCSVIn = "ipinfoLiteASNCSV"
	DescIPInfoLiteASNCSVIn = "Convert IPInfo Lite ASN CSV data to other formats"
)

var (
	defaultIPInfoLiteASNCSVFile = filepath.Join("./", "ipinfo", "ipinfo_lite.csv")
)

func init() {
	lib.RegisterInputConfigCreator(TypeIPInfoLiteASNCSVIn, func(action lib.Action, data json.RawMessage) (lib.InputConverter, error) {
		return newIPInfoLiteASNCSVIn(action, data)
	})
	lib.RegisterInputConverter(TypeIPInfoLiteASNCSVIn, &IPInfoLiteASNCSVIn{
		Description: DescIPInfoLiteASNCSVIn,
	})
}

func newIPInfoLiteASNCSVIn(action lib.Action, data json.RawMessage) (lib.InputConverter, error) {
	var tmp struct {
		URI          string                   `json:"uri"`
		Want         GeoLite2ASNCSVWantedList `json:"wantedList"`
		MetadataList map[string][]string      `json:"metadataList"`
		OnlyIPType   lib.IPType               `json:"onlyIPType"`
	}

	if len(data) > 0 {
		if err := json.Unmarshal(data, &tmp); err != nil {
			return nil, err
		}
	}

	if tmp.URI == "" {
		tmp.URI = defaultIPInfoLiteASNCSVFile
	}

	// Filter want list
	wantList := make(map[string][]string) // map[asn][]listname or map[asn][]asn

	wantMap := make(map[string][]string, len(tmp.Want.TypeMapStr)+len(tmp.Want.TypeMapNum))
	for list, asnList := range tmp.Want.TypeMapStr {
		wantMap[list] = append(wantMap[list], asnList...)
	}
	for list, asnList := range tmp.Want.TypeMapNum {
		for _, asn := range asnList {
			wantMap[list] = append(wantMap[list], strconv.FormatUint(uint64(asn), 10))
		}
	}
	wantSlice := append([]string{}, tmp.Want.TypeSliceStr...)
	for _, asn := range tmp.Want.TypeSliceNum {
		wantSlice = append(wantSlice, strconv.FormatUint(uint64(asn), 10))
	}

	for list, asnList := range wantMap {
		list = strings.ToUpper(strings.TrimSpace(list))
		if list == "" {
			continue
		}

		for _, asn := range asnList {
			asn = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asn)), "as")
			if asn == "" {
				continue
			}

			if listArr, found := wantList[asn]; found {
				listArr = append(listArr, list)
				wantList[asn] = listArr
			} else {
				wantList[asn] = []string{list}
			}
		}
	}

	for _, asn := range wantSlice {
		asn = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asn)), "as")
		if asn == "" {
			continue
		}

		wantList[asn] = []string{"AS" + asn}
	}

	metadataList := make(map[string][]string) // map[listname][]as_domain_or_as_name_pattern
	for list, patterns := range tmp.MetadataList {
		list = strings.ToUpper(strings.TrimSpace(list))
		if list == "" {
			continue
		}

		for _, pattern := range patterns {
			pattern = strings.ToLower(strings.TrimSpace(pattern))
			if pattern == "" {
				continue
			}
			metadataList[list] = append(metadataList[list], pattern)
		}
	}

	return &IPInfoLiteASNCSVIn{
		Type:         TypeIPInfoLiteASNCSVIn,
		Action:       action,
		Description:  DescIPInfoLiteASNCSVIn,
		URI:          tmp.URI,
		Want:         wantList,
		MetadataList: metadataList,
		OnlyIPType:   tmp.OnlyIPType,
	}, nil
}

type IPInfoLiteASNCSVIn struct {
	Type         string
	Action       lib.Action
	Description  string
	URI          string
	Want         map[string][]string
	MetadataList map[string][]string
	OnlyIPType   lib.IPType
}

func (g *IPInfoLiteASNCSVIn) GetType() string {
	return g.Type
}

func (g *IPInfoLiteASNCSVIn) GetAction() lib.Action {
	return g.Action
}

func (g *IPInfoLiteASNCSVIn) GetDescription() string {
	return g.Description
}

func (g *IPInfoLiteASNCSVIn) Input(container lib.Container) (lib.Container, error) {
	entries := make(map[string]lib.Entry)

	if err := g.process(g.URI, entries); err != nil {
		return nil, err
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("❌ [type %s | action %s] no entry is generated", g.Type, g.Action)
	}

	ignoreIPType := lib.GetIgnoreIPType(g.OnlyIPType)

	for _, entry := range entries {
		switch g.Action {
		case lib.ActionAdd:
			if err := container.Add(entry, ignoreIPType); err != nil {
				return nil, err
			}
		case lib.ActionRemove:
			if err := container.Remove(entry, lib.CaseRemovePrefix, ignoreIPType); err != nil {
				return nil, err
			}
		default:
			return nil, lib.ErrUnknownAction
		}
	}

	return container, nil
}

func (g *IPInfoLiteASNCSVIn) process(file string, entries map[string]lib.Entry) error {
	if entries == nil {
		entries = make(map[string]lib.Entry)
	}

	var f io.ReadCloser
	var err error
	switch {
	case strings.HasPrefix(strings.ToLower(file), "http://"), strings.HasPrefix(strings.ToLower(file), "https://"):
		f, err = lib.GetRemoteURLReader(file)
	default:
		f, err = os.Open(file)
	}

	if err != nil {
		return err
	}
	defer f.Close()

	required := []string{"network", "asn"}
	if len(g.MetadataList) > 0 {
		required = append(required, "as_name", "as_domain")
	}
	reader, err := newIPInfoLiteCSVReader(f, required...)
	if err != nil {
		return err
	}
	defer reader.report(g.Type)

	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		// IPInfo already has "AS" prefix (e.g., "AS13335"); strip it for wantList lookup
		asnRaw := record.ASN
		if asnRaw == "" {
			continue
		}
		asnBare := strings.TrimPrefix(strings.ToLower(asnRaw), "as")

		// IPInfo metadata is the preferred source for service ownership.
		// Hard-coded ASN lists are only used as a fallback when metadata does not match.
		if metadataLists := g.matchMetadata(record); len(metadataLists) > 0 {
			for _, listName := range metadataLists {
				if err := addPrefixToEntries(entries, listName, record.Network); err != nil {
					return err
				}
			}
			continue
		}

		if len(g.Want) == 0 { // it means user wants all ASNs
			asn := strings.ToUpper(asnRaw) // default list name is in "AS12345" format
			if err := addPrefixToEntries(entries, asn, record.Network); err != nil {
				return err
			}
			continue
		}

		// it means user wants specific ASNs or customized lists with specific ASNs
		if listArr, found := g.Want[asnBare]; found {
			for _, listName := range listArr {
				if err := addPrefixToEntries(entries, listName, record.Network); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func (g *IPInfoLiteASNCSVIn) matchMetadata(record ipinfoLiteCSVRecord) []string {
	if len(g.MetadataList) == 0 {
		return nil
	}

	asName := strings.ToLower(record.ASName)
	asDomain := strings.ToLower(record.ASDomain)
	if asName == "" && asDomain == "" {
		return nil
	}

	matched := make([]string, 0)
	for listName, patterns := range g.MetadataList {
		for _, pattern := range patterns {
			if matchIPInfoASNMetadata(pattern, asDomain, asName) {
				matched = append(matched, listName)
				break
			}
		}
	}

	slices.Sort(matched)

	return matched
}

func matchIPInfoASNMetadata(pattern string, asDomain string, asName string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}

	if strings.Contains(pattern, ".") {
		return asDomain == pattern || strings.HasSuffix(asDomain, "."+pattern)
	}

	return strings.Contains(asDomain, pattern) || strings.Contains(asName, pattern)
}

func addPrefixToEntries(entries map[string]lib.Entry, listName string, prefix string) error {
	entry, got := entries[listName]
	if !got {
		entry = lib.NewEntry(listName)
	}
	if err := entry.AddPrefix(prefix); err != nil {
		return err
	}
	entries[listName] = entry

	return nil
}
