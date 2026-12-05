package hostmetrics

import (
	"math"
	"testing"
)

// The instance names and values are invented. They follow the shape of the counter instances.
const (
	luidA = "luid_0x00000000_0x0000A1B2"
	luidB = "luid_0x00000000_0x0000C3D4"
)

var testAdapters = map[string]adapterInfo{
	"0x00000000_0x0000a1b2": {Name: "Example Integrated", Vendor: 0x8086},
	"0x00000000_0x0000c3d4": {Name: "Example Discrete", Vendor: vendorNVIDIA, Memory: 8 << 30},
}

func TestPDHEnginesAreSummedPerEngineAndMaxedPerAdapter(t *testing.T) {
	engines := []pdhCounter{
		{"pid_1_" + luidA + "_phys_0_eng_0_engtype_3D", 20},
		{"pid_2_" + luidA + "_phys_0_eng_0_engtype_3D", 15}, // same engine, other process: 35
		{"pid_1_" + luidA + "_phys_0_eng_1_engtype_VideoDecode", 10},
	}
	memory := []pdhCounter{{luidA + "_phys_0", 1 << 30}}
	adapters := map[string]adapterInfo{"0x00000000_0x0000a1b2": {Name: "Example Integrated", Vendor: 0x8086, Memory: 4 << 30}}
	gpus := pdhGPUs(engines, memory, adapters, false)
	if len(gpus) != 1 || gpus[0].Name != "Example Integrated" || gpus[0].Utilization.Percent != 35 || !gpus[0].Utilization.Available {
		t.Fatalf("gpus = %+v", gpus)
	}
	if m := gpus[0].Memory; !m.Available || m.Used != 1<<30 || m.Total != 4<<30 || m.Percent != 25 {
		t.Fatalf("memory = %+v", m)
	}
}

func TestPDHSeveralAdaptersAndMemoryWithoutTotal(t *testing.T) {
	engines := []pdhCounter{
		{"pid_1_" + luidB + "_phys_0_eng_0_engtype_3D", 90},
		{"pid_1_" + luidA + "_phys_0_eng_0_engtype_3D", 5},
		{"pid_9_" + luidA + "_phys_0_eng_0_engtype_3D", 200}, // sums past 100: clamped
	}
	memory := []pdhCounter{{luidA + "_phys_0", 100}}
	gpus := pdhGPUs(engines, memory, testAdapters, false)
	if len(gpus) != 2 || gpus[0].Utilization.Percent != 100 || gpus[1].Utilization.Percent != 90 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if gpus[0].Memory.Available {
		t.Fatalf("memory without a total must not be available: %+v", gpus[0].Memory)
	}
}

func TestPDHNoDoubleCountWithNVIDIA(t *testing.T) {
	engines := []pdhCounter{
		{"pid_1_" + luidA + "_phys_0_eng_0_engtype_3D", 10},
		{"pid_1_" + luidB + "_phys_0_eng_0_engtype_3D", 90},
		{"pid_1_luid_0x00000000_0x0000FFFF_phys_0_eng_0_engtype_3D", 50}, // vendor unknown
	}
	gpus := pdhGPUs(engines, nil, testAdapters, true)
	if len(gpus) != 1 || gpus[0].Name != "Example Integrated" {
		t.Fatalf("gpus = %+v", gpus)
	}
	// Without NVIDIA GPUs from nvidia-smi, every adapter counts, the unknown one by a generic name.
	if gpus := pdhGPUs(engines, nil, testAdapters, false); len(gpus) != 3 || gpus[2].Name != "GPU" {
		t.Fatalf("gpus = %+v", gpus)
	}
}

func TestPDHIgnoresNonsenseAndSoftwareRenderer(t *testing.T) {
	engines := []pdhCounter{
		{"nonsense", 50},
		{"luid_0xZZ_0x1_phys_0", 50},
		{"luid_0x1", 50},
		{"pid_1_" + luidA + "_phys_0_eng_0_engtype_3D", math.NaN()},
		{"pid_1_" + luidA + "_phys_0_eng_0_engtype_3D", -4},
		{"pid_1_luid_0x00000000_0x00000001_phys_0_eng_0_engtype_3D", 40},
	}
	adapters := map[string]adapterInfo{"0x00000000_0x00000001": {Name: "Basic Render", Vendor: vendorMicrosoft}}
	if gpus := pdhGPUs(engines, nil, adapters, false); len(gpus) != 0 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if gpus := pdhGPUs(nil, nil, testAdapters, false); len(gpus) != 0 {
		t.Fatalf("no instances: gpus = %+v", gpus)
	}
}
