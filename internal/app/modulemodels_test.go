package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	modelPath    = "/api/v1/vocabularies/device-models"
	benchDrawing = `<svg xmlns="http://www.w3.org/2000/svg"><circle r="3"/></svg>`
)

func driverWithDrawing(instance, driver, model string) string {
	return `{"kind":"driver","name":"` + instance + `","type":"com.github.aux.acme.bench/` + driver + `",
		"runtime":"service","enabled":true,"required":false,
		"service":{"path":"/nonexistent","checksum":"sha256:` + strings.Repeat("a", 64) + `","contract_major":1},
		"module":{"version":"0.2.0","driver":{
			"baseline":{"core.command.home":{"flag":true}},
			"dialect":{"needs":"address","models":[{
				"model":"` + model + `","display_name":"Bench One","vendor":"Bench Works","tool_changer":true,
				"artwork":{"media_type":"image/svg+xml","bytes":"` + base64.StdEncoding.EncodeToString([]byte(benchDrawing)) + `"}
			}]}
		}}}`
}

func startWithDrivers(t *testing.T, config string, drivers ...string) *process {
	t.Helper()

	dir := t.TempDir()
	overlay := `{"version":1,"instances":[` + strings.Join(drivers, ",") + `]}`
	write(t, filepath.Join(dir, "config.d", "resources.json"), overlay)

	return start(t, dir, config)
}

func TestDriverModuleServesOneModelAndDrawingPerType(t *testing.T) {
	t.Parallel()

	running := startWithDrivers(t, "core:\n  modules_enabled: true\n",
		driverWithDrawing("private-east", "bench", "Bench_One"),
		driverWithDrawing("private-west", "bench", "Bench_One"))
	read := running.get(t, modelPath)
	require.Equal(t, http.StatusOK, read.status)
	require.NotContains(t, read.body, "private-")

	var body struct {
		Items []struct {
			Model       string `json:"model"`
			Connector   string `json:"connector"`
			Artwork     string `json:"artwork"`
			ToolChanger bool   `json:"tool_changer"`
		} `json:"items"`
	}

	require.NoError(t, json.Unmarshal([]byte(read.body), &body))

	var paths []string
	for _, row := range body.Items {
		if row.Model == "Bench_One" {
			require.Equal(t, "bench", row.Connector)
			require.True(t, row.ToolChanger)
			paths = append(paths, row.Artwork)
		}
	}

	require.Equal(t, []string{modelPath + "/Bench_One/artwork"}, paths)
	art := running.get(t, paths[0])
	require.Equal(t, http.StatusOK, art.status)
	require.Equal(t, benchDrawing, art.body)
	require.Equal(t, "image/svg+xml", art.header.Get("Content-Type"))
	require.Equal(t, "nosniff", art.header.Get("X-Content-Type-Options"))
	require.Contains(t, art.header.Get("Content-Security-Policy"), "default-src 'none'")
}

func TestDriverModuleModelsRespectTheStartupSwitches(t *testing.T) {
	t.Parallel()

	const on = "core:\n  modules_enabled: true\n"

	driver := driverWithDrawing("east", "bench", "Bench_One")
	for _, tc := range []struct {
		name, config, entry string
	}{
		{"modules off", "core:\n  modules_enabled: false\n", driver},
		{"driver off", on, strings.Replace(driver, `"enabled":true`, `"enabled":false`, 1)},
		{"not a driver", on, strings.Replace(driver, `"kind":"driver"`, `"kind":"sink"`, 1)},
		{"bad artwork", on, strings.Replace(driver, "image/svg+xml", "image/png", 1)},
		{"no verbs", on, strings.Replace(driver, `"flag":true`, `"flag":false`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			running := startWithDrivers(t, tc.config, tc.entry)
			read := running.get(t, modelPath)
			require.Equal(t, http.StatusOK, read.status)
			require.NotContains(t, read.body, "Bench_One")
			require.Equal(t, http.StatusNotFound, running.get(t, modelPath+"/Bench_One/artwork").status)
		})
	}
}

func TestDriverModuleModelCollisionsRefuseTheArtwork(t *testing.T) {
	t.Parallel()

	running := startWithDrivers(t, "core:\n  modules_enabled: true\n",
		driverWithDrawing("east", "bench", "Bench_One"),
		driverWithDrawing("west", "other", "bench-one"),
		driverWithDrawing("north", "third", "MK4S"))
	read := running.get(t, modelPath)
	require.Equal(t, http.StatusOK, read.status)

	var body struct {
		Refused []struct {
			Qualified string `json:"qualified"`
			Model     string `json:"model"`
		} `json:"refused"`
	}

	require.NoError(t, json.Unmarshal([]byte(read.body), &body))

	refused := map[string]string{}
	for _, row := range body.Refused {
		refused[row.Qualified] = row.Model
	}

	for driver, model := range map[string]string{"bench": "Bench_One", "other": "bench-one", "third": "MK4S"} {
		require.Equal(t, model, refused["com.github.aux.acme.bench/"+driver])
		require.Equal(t, http.StatusNotFound, running.get(t, modelPath+"/"+model+"/artwork").status)
	}
}
