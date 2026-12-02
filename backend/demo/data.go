package main

// The demo's content. Every name, chat, file and number here is invented.
import (
	"time"
)

const root = "/home/demo/weather-station"

var opus = obj{"instanceId": "claudeAgent", "model": "claude-opus-5-5", "options": []any{obj{"id": "effort", "value": "high"}}}
var sonnet = obj{"instanceId": "claudeAgent", "model": "claude-sonnet-5-5", "options": []any{obj{"id": "effort", "value": "medium"}}}
var codex = obj{"instanceId": "codex", "model": "gpt-6-codex", "options": []any{obj{"id": "reasoningEffort", "value": "high"}}}

var projects = []obj{
	{"id": "weather", "title": "weather-station", "workspaceRoot": root, "defaultModelSelection": opus},
	{"id": "notes", "title": "notes-app", "workspaceRoot": "/home/demo/notes-app", "defaultModelSelection": codex},
}

func newServer(now time.Time) *server {
	ago := func(d time.Duration) string { return now.Add(-d).UTC().Format(time.RFC3339) }
	head := func(id, title, project, status string, model obj, updated time.Duration, more obj) obj {
		h := obj{"id": id, "title": title, "projectId": project, "status": status, "modelSelection": model,
			"runtimeMode": "full-access", "interactionMode": "default", "createdAt": ago(updated + 2*time.Hour),
			"updatedAt": ago(updated), "latestUserMessageAt": ago(updated), "latestRunId": "run-" + id,
			"latestRunRequestedAt": ago(updated), "latestRunStartedAt": ago(updated)}
		if status == "completed" {
			h["latestRunCompletedAt"] = ago(updated)
		}
		for k, v := range more {
			h[k] = v
		}
		return h
	}
	s := &server{start: now, threads: map[string]obj{}, term: terminal}
	s.heads = []obj{
		head("wind", "Add a wind chart to the dashboard", "weather", "running", opus, 4*time.Minute, obj{
			"activityRunStatus": "running", "activeRunId": "wind-2", "latestRunId": "wind-2", "branch": "wind-chart",
			"latestRunRequestedAt": ago(4 * time.Minute), "latestRunStartedAt": ago(4 * time.Minute)}),
		head("sensor", "Fix the flaky sensor test", "weather", "waiting", sonnet, 9*time.Minute, obj{
			"runtimeMode": "approval-required", "pendingRuntimeRequest": obj{"id": "req-sensor", "kind": "command", "createdAt": ago(9 * time.Minute)}}),
		head("database", "Which database for the readings?", "weather", "waiting", opus, 21*time.Minute, obj{
			"interactionMode": "plan", "pendingRuntimeRequest": obj{"id": "req-database", "kind": "user_input", "blocking": true}}),
		head("release", "Release notes for 0.4", "weather", "completed", opus, 3*time.Hour, obj{"pinnedAt": ago(26 * time.Hour)}),
		head("search", "Search over all notes", "notes", "completed", codex, 50*time.Minute, nil),
		head("config", "Rename the config keys", "weather", "failed", sonnet, 5*time.Hour, obj{"lastError": "The provider session ended. Send a message to go on."}),
		head("export", "Export a note to Markdown", "notes", "completed", codex, 26*time.Hour, nil),
		head("rain", "Rain total per day", "weather", "completed", opus, 3*24*time.Hour, obj{"settledOverride": "settled", "settledAt": ago(2 * 24 * time.Hour)}),
		head("tags", "Tags with colours", "notes", "completed", codex, 6*24*time.Hour, obj{"settledOverride": "settled", "settledAt": ago(5 * 24 * time.Hour)}),
	}

	item := func(n int64, id, typ, run string, at time.Duration, more obj) obj {
		it := obj{"id": id, "type": typ, "ordinal": n, "runId": run, "status": "completed", "startedAt": ago(at), "updatedAt": ago(at)}
		for k, v := range more {
			it[k] = v
		}
		return it
	}
	command := func(n int64, run, input string, at time.Duration) obj {
		return item(n, "c"+run+input, "command_execution", run, at, obj{"input": input, "title": "Run command"})
	}

	// The chat that is working: one finished turn with its work log, one turn under way.
	windMsgs := []obj{
		item(0, "wind-u1", "user_message", "wind-1", 34*time.Minute, obj{"text": "Add a wind chart to the dashboard: speed and gusts for the last 24 hours, in the style of the temperature chart."}),
		item(9, "wind-a1", "assistant_message", "wind-1", 31*time.Minute, obj{"text": "The dashboard has a wind chart now.\n\n" +
			"- `charts/wind.py` draws the **speed** as a line and the **gusts** as dots, one point per ten minutes.\n" +
			"- `dashboard.py` shows it under the temperature chart, with the same axis and grid.\n" +
			"- A day without readings gives an empty chart with the note *no data*, not an error.\n\n" +
			"```\n$ pytest tests/test_wind.py\n4 passed in 0.31s\n```\n\n" +
			"Not done: the chart has no unit switch. It shows km/h, as the sensor reports it."}),
		item(10, "wind-u2", "user_message", "wind-2", 4*time.Minute, obj{"text": "Good. Now mark every gust above 60 km/h and say in the title how many there were."}),
		item(13, "wind-a2", "assistant_message", "wind-2", 1*time.Minute, obj{"streaming": true, "text": "The gust series gets a threshold. I am adding the count to the title and a test with a stormy day."}),
	}
	vis := []any{}
	for i, m := range windMsgs {
		vis = append(vis, visible(i, "wind", m))
	}
	s.threads["wind"] = obj{
		"runs": []any{
			obj{"id": "wind-1", "ordinal": 1, "status": "completed", "requestedAt": ago(34 * time.Minute), "startedAt": ago(34 * time.Minute), "completedAt": ago(31*time.Minute + 13*time.Second)},
			obj{"id": "wind-2", "ordinal": 2, "status": "running", "requestedAt": ago(4 * time.Minute), "startedAt": ago(4 * time.Minute)},
		},
		"messages": []any{}, "runtimeRequests": []any{}, "visibleTurnItems": vis,
		"checkpoints": []any{obj{"status": "ready", "appRunOrdinal": 1}},
		"turnItems": []any{
			command(1, "wind-1", "ls charts tests", 34*time.Minute),
			item(2, "wind-s", "file_search", "wind-1", 34*time.Minute, obj{"title": "temperature chart"}),
			command(3, "wind-1", "sed -n 1,80p charts/temperature.py", 33*time.Minute),
			item(4, "wind-e1", "file_change", "wind-1", 33*time.Minute, obj{"title": "charts/wind.py", "fileName": "charts/wind.py"}),
			item(5, "wind-e2", "file_change", "wind-1", 32*time.Minute, obj{"title": "dashboard.py", "fileName": "dashboard.py"}),
			item(6, "wind-e3", "file_change", "wind-1", 32*time.Minute, obj{"title": "tests/test_wind.py", "fileName": "tests/test_wind.py"}),
			command(7, "wind-1", "pytest tests/test_wind.py", 32*time.Minute),
			item(8, "wind-cp", "checkpoint", "wind-1", 31*time.Minute, obj{"files": []any{
				obj{"path": "charts/wind.py", "kind": "added", "additions": 12, "deletions": 0},
				obj{"path": "dashboard.py", "kind": "modified", "additions": 2, "deletions": 1},
				obj{"path": "tests/test_wind.py", "kind": "added", "additions": 5, "deletions": 0}}}),
			command(11, "wind-2", "grep -n gust charts/wind.py", 3*time.Minute),
			item(12, "wind-e4", "file_change", "wind-2", 2*time.Minute, obj{"title": "charts/wind.py", "fileName": "charts/wind.py"}),
		},
	}

	// A chat that waits for an approval.
	s.threads["sensor"] = obj{
		"runs":     []any{obj{"id": "run-sensor", "ordinal": 1, "status": "waiting", "requestedAt": ago(12 * time.Minute), "startedAt": ago(12 * time.Minute)}},
		"messages": []any{}, "checkpoints": []any{},
		"runtimeRequests": []any{obj{"id": "req-sensor", "kind": "command", "status": "pending", "responseCapability": obj{"type": "live"}}},
		"visibleTurnItems": []any{
			visible(0, "sensor", item(0, "sensor-u", "user_message", "run-sensor", 12*time.Minute, obj{"text": "test_sensor_timeout fails about one run in five. Find out why and fix it."})),
			visible(1, "sensor", item(3, "sensor-a", "assistant_message", "run-sensor", 9*time.Minute, obj{"text": "The test waits a fixed 200 ms for the fake sensor, and on a busy machine the sensor thread starts later than that. I want to run the test fifty times to confirm it before I change the wait into a condition."})),
		},
		"turnItems": []any{
			command(1, "run-sensor", "sed -n 1,60p tests/test_sensor.py", 11*time.Minute),
			command(2, "run-sensor", "grep -rn sleep sensors/", 10*time.Minute),
			item(4, "sensor-req", "approval_request", "run-sensor", 9*time.Minute, obj{"requestId": "req-sensor", "requestKind": "command",
				"prompt":  "for i in $(seq 50); do pytest -q tests/test_sensor.py::test_sensor_timeout || break; done",
				"reason":  "Runs the test fifty times in the project folder.",
				"options": []any{obj{"decision": "accept", "label": "Approve"}, obj{"decision": "acceptForSession", "label": "Always allow this session"}, obj{"decision": "decline", "label": "Decline"}}}),
		},
	}

	// A chat that waits for an answer.
	s.threads["database"] = obj{
		"runs":     []any{obj{"id": "run-database", "ordinal": 1, "status": "waiting", "requestedAt": ago(23 * time.Minute), "startedAt": ago(23 * time.Minute)}},
		"messages": []any{}, "checkpoints": []any{},
		"runtimeRequests": []any{obj{"id": "req-database", "kind": "user_input", "status": "pending", "responseCapability": obj{"type": "live"}}},
		"visibleTurnItems": []any{
			visible(0, "database", item(0, "database-u", "user_message", "run-database", 23*time.Minute, obj{"text": "The readings are in one CSV file per day. Plan a move to a database. Ask me what you need to know."})),
			visible(1, "database", item(1, "database-a", "assistant_message", "run-database", 21*time.Minute, obj{"text": "There are 412 daily files, about 59,000 readings in all, and one writer: the station itself. Two things decide the plan."})),
		},
		"turnItems": []any{
			command(1, "run-database", "ls data | wc -l", 22*time.Minute),
			item(2, "database-req", "user_input_request", "run-database", 21*time.Minute, obj{"requestId": "req-database", "responseMode": "live",
				"questions": []any{
					obj{"id": "engine", "header": "Database", "question": "Which database should hold the readings?", "multiSelect": false, "allowCustomAnswer": true, "options": []any{
						obj{"label": "SQLite", "description": "One file beside the code. Enough for one writer.", "value": "sqlite"},
						obj{"label": "PostgreSQL", "description": "A server of its own. For several stations later.", "value": "postgres"}}},
					obj{"id": "history", "header": "Old files", "question": "What happens to the CSV files after the import?", "multiSelect": false, "allowCustomAnswer": true, "options": []any{
						obj{"label": "Keep them", "description": "Read-only, as a backup.", "value": "keep"},
						obj{"label": "Archive them", "description": "One compressed file per year.", "value": "archive"}}},
				}}),
		},
	}
	return s
}

func config(now time.Time) obj {
	in := func(d time.Duration) string { return now.Add(d).UTC().Format(time.RFC3339) }
	effort := func(id string, def string, levels ...string) obj {
		opts := []any{}
		for _, l := range levels {
			opts = append(opts, obj{"id": l, "label": map[string]string{"low": "Low", "medium": "Medium", "high": "High", "xhigh": "Extra high"}[l], "isDefault": l == def})
		}
		return obj{"capabilities": obj{"optionDescriptors": []any{obj{"id": id, "type": "select", "options": opts, "currentValue": def}}}}
	}
	model := func(slug, name string, e obj) obj {
		e["slug"], e["name"] = slug, name
		return e
	}
	return obj{"providers": []any{
		obj{"instanceId": "claudeAgent", "driver": "claudeAgent", "displayName": "Claude", "enabled": true, "installed": true, "status": "ready",
			"auth": obj{"label": "Max", "email": "demo@example.com"},
			"models": []any{
				model("claude-opus-5-5", "Claude Opus 5.5", effort("effort", "high", "low", "medium", "high", "xhigh")),
				model("claude-sonnet-5-5", "Claude Sonnet 5.5", effort("effort", "medium", "low", "medium", "high")),
				model("claude-haiku-5-5", "Claude Haiku 5.5", obj{}),
			},
			"usageLimits": obj{"checkedAt": in(-time.Minute), "windows": []any{
				obj{"id": "five_hour", "kind": "session", "label": "Session", "usedPercent": 38, "resetsAt": in(2*time.Hour + 10*time.Minute), "windowDurationMins": 300},
				obj{"id": "seven_day", "kind": "weekly", "label": "Weekly", "usedPercent": 61, "resetsAt": in(3*24*time.Hour + 4*time.Hour), "windowDurationMins": 10080}}}},
		obj{"instanceId": "codex", "driver": "codex", "displayName": "Codex", "enabled": true, "installed": true, "status": "ready",
			"auth":   obj{"label": "Plus", "email": "demo@example.com"},
			"models": []any{model("gpt-6-codex", "GPT-6 Codex", effort("reasoningEffort", "medium", "low", "medium", "high"))},
			"usageLimits": obj{"checkedAt": in(-time.Minute), "windows": []any{
				obj{"id": "primary", "kind": "weekly", "label": "Weekly", "usedPercent": 17, "resetsAt": in(5*24*time.Hour + 9*time.Hour), "windowDurationMins": 10080}}}},
	}, "usageLimitSources": []any{}}
}

var gitStatus = obj{"refName": "wind-chart", "hasWorkingTreeChanges": true, "hasUpstream": true, "aheadCount": 1, "behindCount": 0, "pr": nil,
	"workingTree": obj{"insertions": 19, "deletions": 1, "files": []any{
		obj{"status": "A", "path": "charts/wind.py", "insertions": 12, "deletions": 0},
		obj{"status": "M", "path": "dashboard.py", "insertions": 2, "deletions": 1},
		obj{"status": "A", "path": "tests/test_wind.py", "insertions": 5, "deletions": 0}}}}

const windPy = `"""The wind chart: speed as a line, gusts as dots."""
from charts.base import Chart, last_hours


def wind_chart(readings, hours=24):
    rows = last_hours(readings, hours)
    chart = Chart(title="Wind", unit="km/h")
    if not rows:
        return chart.note("no data")
    chart.line([(r.time, r.wind_speed) for r in rows], label="speed")
    chart.dots([(r.time, r.wind_gust) for r in rows], label="gusts")
    return chart
`

var files = map[string]string{
	"README.md":              "# weather-station\n\nReads the sensors on the roof every ten minutes and draws a dashboard.\n\n    python dashboard.py --open\n",
	"dashboard.py":           "from charts.temperature import temperature_chart\nfrom charts.wind import wind_chart\nfrom store import readings\n\n\ndef dashboard():\n    rows = readings()\n    return [temperature_chart(rows), wind_chart(rows)]\n",
	"store.py":               "import csv\nfrom pathlib import Path\n\n\ndef readings(folder=Path(\"data\")):\n    for day in sorted(folder.glob(\"*.csv\")):\n        with day.open() as f:\n            yield from csv.DictReader(f)\n",
	"charts/base.py":         "class Chart:\n    def __init__(self, title, unit):\n        self.title, self.unit, self.series = title, unit, []\n",
	"charts/temperature.py":  "from charts.base import Chart, last_hours\n\n\ndef temperature_chart(readings, hours=24):\n    rows = last_hours(readings, hours)\n    chart = Chart(title=\"Temperature\", unit=\"°C\")\n    chart.line([(r.time, r.temperature) for r in rows], label=\"air\")\n    return chart\n",
	"charts/wind.py":         windPy,
	"sensors/anemometer.py":  "def read():\n    \"\"\"Wind speed and the strongest gust of the last ten minutes, in km/h.\"\"\"\n    ...\n",
	"sensors/thermometer.py": "def read():\n    \"\"\"Air temperature in °C.\"\"\"\n    ...\n",
	"tests/test_sensor.py":   "def test_sensor_timeout(fake_sensor):\n    ...\n",
	"tests/test_wind.py":     "from charts.wind import wind_chart\n\n\ndef test_empty_day_has_a_note():\n    assert wind_chart([]).notes == [\"no data\"]\n",
	"data/2026-03-14.csv":    "time,temperature,wind_speed,wind_gust\n00:00,4.1,12,19\n00:10,4.0,14,23\n",
	"pyproject.toml":         "[project]\nname = \"weather-station\"\nversion = \"0.4.0\"\n",
}

const patch = `diff --git a/charts/wind.py b/charts/wind.py
new file mode 100644
index 0000000..8c1f2aa
--- /dev/null
+++ b/charts/wind.py
@@ -0,0 +1,12 @@
+"""The wind chart: speed as a line, gusts as dots."""
+from charts.base import Chart, last_hours
+
+
+def wind_chart(readings, hours=24):
+    rows = last_hours(readings, hours)
+    chart = Chart(title="Wind", unit="km/h")
+    if not rows:
+        return chart.note("no data")
+    chart.line([(r.time, r.wind_speed) for r in rows], label="speed")
+    chart.dots([(r.time, r.wind_gust) for r in rows], label="gusts")
+    return chart
diff --git a/dashboard.py b/dashboard.py
index 51b0d7e..a94c3f0 100644
--- a/dashboard.py
+++ b/dashboard.py
@@ -1,7 +1,8 @@
 from charts.temperature import temperature_chart
+from charts.wind import wind_chart
 from store import readings


 def dashboard():
     rows = readings()
-    return [temperature_chart(rows)]
+    return [temperature_chart(rows), wind_chart(rows)]
diff --git a/tests/test_wind.py b/tests/test_wind.py
new file mode 100644
index 0000000..3be9d04
--- /dev/null
+++ b/tests/test_wind.py
@@ -0,0 +1,5 @@
+from charts.wind import wind_chart
+
+
+def test_empty_day_has_a_note():
+    assert wind_chart([]).notes == ["no data"]
`

const terminal = "$ git status --short\r\n" +
	"\x1b[32mA \x1b[0m charts/wind.py\r\n" +
	"\x1b[31m M\x1b[0m dashboard.py\r\n" +
	"\x1b[32mA \x1b[0m tests/test_wind.py\r\n" +
	"$ pytest -q\r\n" +
	"......................                                             [100%]\r\n" +
	"\x1b[32m22 passed\x1b[0m in 0.84s\r\n" +
	"$ python dashboard.py --check\r\n" +
	"temperature  144 points  ok\r\n" +
	"wind         144 points  ok\r\n" +
	"\x1b[33mwarning:\x1b[0m 3 readings without a gust value\r\n" +
	"$ "
