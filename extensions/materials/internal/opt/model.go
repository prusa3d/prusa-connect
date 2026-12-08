// Package opt reads the OpenPrintTag database ZIP into plain structs.
package opt

import "strings"

// Limits bound a ZIP so a zip bomb is refused. Total and File count the
// bytes actually read, not what the headers claim.
type Limits struct {
	Entries     int
	Total, File int64
}

//nolint:mnd // the zip limits of the constraints: entries, 64 MiB total, 1 MiB a file.
var DefaultLimits = Limits{Entries: 50_000, Total: 64 << 20, File: 1 << 20}

type Meta struct{ DataHash, LastModified string }

type Brand struct {
	UUID string `json:"uuid"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Container struct {
	UUID, Slug, BrandSlug, Name string
	EmptyWeightG                *float64
}

type Material struct {
	UUID         string `json:"uuid"`
	Slug         string `json:"slug"`
	BrandSlug    string `json:"brand_slug"`
	Name         string `json:"name"`
	Class        string `json:"class"`
	Type         string `json:"type"`
	Abbreviation string `json:"abbreviation"`
	ColorRGBA    string `json:"color_rgba"`

	Density              *float64 `json:"density,omitempty"`
	HardnessShoreD       *float64 `json:"hardness_shore_d,omitempty"`
	TransmissionDistance *float64 `json:"transmission_distance,omitempty"`

	MinPrintTemp   *int `json:"min_print_temp,omitempty"`
	MaxPrintTemp   *int `json:"max_print_temp,omitempty"`
	PreheatTemp    *int `json:"preheat_temp,omitempty"`
	MinBedTemp     *int `json:"min_bed_temp,omitempty"`
	MaxBedTemp     *int `json:"max_bed_temp,omitempty"`
	ChamberTemp    *int `json:"chamber_temp,omitempty"`
	MinChamberTemp *int `json:"min_chamber_temp,omitempty"`
	MaxChamberTemp *int `json:"max_chamber_temp,omitempty"`
	DryingTemp     *int `json:"drying_temp,omitempty"`
	DryingTimeMin  *int `json:"drying_time_min,omitempty"`

	MinNozzleDiameter *float64 `json:"min_nozzle_diameter,omitempty"`
	HardnessShoreA    *float64 `json:"hardness_shore_a,omitempty"`
	RALCode           string   `json:"ral_code,omitempty"`
	// SecondaryColors are the material's other colours, each as ColorRGBA is.
	SecondaryColors []string `json:"secondary_colors,omitempty"`
	// Certifications and Tags are the catalogue's own identifiers, such as
	// ul_2904 and abrasive.
	Certifications []string `json:"certifications,omitempty"`
	Tags           []string `json:"tags,omitempty"`

	// URL is the material's page at its maker, an https address.
	URL string `json:"url,omitempty"`
	// Photos are the catalogue's pictures of the material, in its order.
	Photos []Photo `json:"photos,omitempty"`
}

// PhotoHost is where the catalogue keeps its photos. The module fetches a
// photo from this host only, so it never reaches a site the operator did not
// approve in module.yaml.
const PhotoHost = "files.openprinttag.org"

// ServedPhoto answers the first photo the module fetches and serves: the
// first on PhotoHost. "" when there is none.
func ServedPhoto(photos []Photo) string {
	for _, p := range photos {
		if strings.HasPrefix(p.URL, "https://"+PhotoHost+"/") {
			return p.URL
		}
	}

	return ""
}

// Photo is one picture of a material: an https address, and what it shows,
// such as "package" or "print". The catalogue mostly says "unspecified".
type Photo struct {
	URL  string `json:"url"  yaml:"url"`
	Type string `json:"type" yaml:"type"`
}

type Package struct {
	UUID          string `json:"uuid"`
	Slug          string `json:"slug"`
	Class         string `json:"class"`
	MaterialSlug  string `json:"material_slug"`
	ContainerSlug string `json:"container_slug"`
	GTIN          string `json:"gtin"`

	NetWeightG *float64 `json:"net_weight_g,omitempty"`
	DiameterUM *int     `json:"diameter_um,omitempty"`
	LengthMM   *int     `json:"length_mm,omitempty"`
}

type Snapshot struct {
	Meta       Meta
	Brands     []Brand
	Containers []Container
	Materials  []Material
	Packages   []Package
	// Skipped counts YAML files that did not parse or had no uuid.
	Skipped int
}
