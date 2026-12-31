package main

import (
	"encoding/xml"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// These methods must be reported, even if a class gets renamed or filtered.
var requiredJVM = map[string][]string{
	"gopher.nms.WatchedPipelineTest": {"selectsObjectDecodingOnlyForObserversOnTheObjectSide", "contextChangesReachThePlayerWatcher",
		"failedBulkChangeStillReportsInstalledHandlers", "aFailedRefreshKeepsTheOriginalPipelineError"},
	"gopher.nms.PacketCrewTest":      {"aSlowPlayerDoesNotHoldUpTheOthers", "aBarrierCanSplitOneHandOver", "nothingGetsLostOrChangesPlacesInACrowd"},
	"gopher.nms.PacketLoopTest":      {"tasksMakeProgressDuringContinuousOutput", "runsDelayedTasksWhenTheyAreDue"},
	"gopher.nms.ChunkDictionaryTest": {"retainedOutputsAreIndependentOfTheSlotAndOtherPlayers", "rejectsUnknownOrIncompleteDefinitions"},
	"gopher.link.PacketPortTest":     {"aStreamOfLargeRecordsYieldsToOtherTasks", "interactiveRecordsEndTheTurnWithoutOvertakingEarlierOutput", "fragmentedSlicesSurviveSourceReuseAndRingWrap"},
}

type junit struct {
	XMLName xml.Name `xml:"testsuite"`
	Cases   []struct {
		Name    string    `xml:"name,attr"`
		Class   string    `xml:"classname,attr"`
		Skipped *struct{} `xml:"skipped"`
		Failure *struct{} `xml:"failure"`
		Error   *struct{} `xml:"error"`
	} `xml:"testcase"`
}

func (j junit) result(class, method string) test {
	hits := 0
	for _, c := range j.Cases {
		if c.Class == class && strings.TrimSuffix(c.Name, "()") == method {
			if c.Failure != nil || c.Error != nil {
				return test{Status: fail}
			}
			if c.Skipped != nil {
				return test{Status: incomplete, Detail: "skipped"}
			}
			hits++
		}
	}
	if hits != 1 {
		return test{Status: incomplete, Detail: fmt.Sprintf("%d test results", hits)}
	}
	return test{Status: pass}
}

const hostJar = "bridge/host/build/libs/gopher-host.jar"

// Build and test together. Never import the results left by an earlier
// invocation after a failed Gradle command.
func (r *report) bridge(offline bool) bool {
	program := "gradlew"
	if runtime.GOOS == "windows" {
		program = "gradlew.bat"
	}
	args := []string{":host:jar", ":host:test", "--rerun"}
	for _, class := range slices.Sorted(maps.Keys(requiredJVM)) {
		args = append(args, "--tests", class)
	}
	if offline {
		args = append(args, "--offline")
	}
	executable, err := filepath.Abs(filepath.Join("bridge", program))
	if err != nil {
		r.problem(incomplete, err.Error())
		return false
	}
	cmd := exec.Command(executable, args...)
	cmd.Dir = "bridge"
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		r.problem(fail, "Gradle: "+err.Error())
		return false
	}
	n := len(r.Problems)
	for class, methods := range requiredJVM {
		file := "bridge/host/build/test-results/test/TEST-" + class + ".xml"
		raw, err := os.ReadFile(file)
		var j junit
		if err != nil || xml.Unmarshal(raw, &j) != nil {
			r.problem(incomplete, "no valid JUnit report for "+class)
			continue
		}
		for _, m := range methods {
			r.add(class+"."+m, j.result(class, m))
		}
	}
	r.file("host", hostJar)
	r.file("Snoop", "bridge/host/build/testPlugins/snoop.jar")
	return len(r.Problems) == n
}
