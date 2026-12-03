"""Exercise the episode commands against a real reviewed rv binary."""

import hashlib
import json
import os
from datetime import datetime, timezone
from pathlib import Path
import subprocess
import tempfile
import unittest

PROVIDER = "stanimirivanov/perfeng-control-plane"
CONSUMER = "stanimirivanov/argus"
TARGET = "performance-catalog"
OWNER = "stanimirivanov"
BASE = "a" * 40
HEAD = "b" * 40
PR = {"number": 123, "head": HEAD}
TOOL = Path(__file__).with_name("episode.py")


def encode(value):
    return json.dumps(value, sort_keys=True).encode() + b"\n"


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


class EpisodeTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.objects = self.root / "objects"
        self.objects.mkdir(mode=0o700)
        self.registry = self.root / "registry"
        self.registry.mkdir(mode=0o700)
        self.episode = self.root / "episode"
        self.rv = Path(os.environ["RV"]).resolve()
        self.key = self.root / "signer"
        self.assertEqual(self.call("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", self.key).returncode, 0)
        self.signers = self.root / "signers"
        principals = [f"{OWNER}/{CONSUMER}", "argus-perfeng-owner", "argus-perfeng-custodian",
                      "argus-perfeng-worker", "argus-perfeng-billing"]
        self.signers.write_text("".join(
            principal + " " + self.key.with_suffix(".pub").read_text() for principal in principals))
        self.signers.chmod(0o600)
        self.seed = self.retain({"fixture": "seed"})
        self.environment = self.retain({"fixture": "isolated linux/amd64"})
        self.event_at = "2024-01-02T03:04:05Z"
        self.build_at = "2024-01-02T03:05:05Z"
        self.command = self.root / "approved-route"
        self.command.write_text('''#!/usr/bin/python3
import json
import os
import sys
from pathlib import Path
request = json.load(sys.stdin)
registration = request["receipt"]["registration"]
run = os.environ["ARGUS_PERFENG_RUN_ATTEMPT"]
assert "EPISODE_TEST_SECRET" not in os.environ
assert os.environ["ARGUS_PERFENG_BASELINE_ARCHIVE"] and os.environ["ARGUS_PERFENG_CANDIDATE_ARCHIVE"]
for name, text in (("SEED", "seed"), ("ENVIRONMENT", "isolated linux/amd64")):
    staged = Path(os.environ["ARGUS_PERFENG_" + name])
    assert staged.parent.name != "objects"
    assert staged.stat().st_mode & 0o277 == 0
    assert json.loads(staged.read_bytes()) == {"fixture": text}
attempts = []
for side in ("baseline", "candidate"):
    interrupted = side == "candidate" and run == "rehearsal/1"
    attempts.append({"producer": registration["runner"], "requestID": request["requestID"],
                     "attemptID": request["requestID"] + "/" + run + "/" + side, "side": side,
                     "mode": "live", "providerSHA256": request[side + "SHA256"],
                     "consumerRevision": registration["consumerRevision"],
                     "assertionRevision": registration["assertionRevision"], **request["scenario"],
                     "outcome": "interrupted" if interrupted else "passed",
                     "output": None if interrupted else {"catalog": "accepted"}})
if run.startswith("https://"):
    receipt = json.loads(Path(os.environ["ARGUS_PERFENG_BUILD_RECEIPT"]).read_bytes())
    proofs = [{"producer": attempt["producer"], "attemptID": attempt["attemptID"], "side": attempt["side"],
               "os": "linux", "architecture": "amd64",
               **{field: receipt[attempt["side"]][field] for field in ("artifact", "manifest", "config")}}
              for attempt in attempts]
    Path(os.environ["ARGUS_PERFENG_IMAGE_EVIDENCE"]).write_text(json.dumps({"images": proofs}))
json.dump({"attempts": attempts}, sys.stdout)
''')
        self.command.chmod(0o700)

    def call(self, *args, data=None, env=None, timeout=None):
        return subprocess.run(args, input=data, capture_output=True, check=False, env=env, timeout=timeout)

    def retain(self, value):
        raw = value if isinstance(value, bytes) else encode(value)
        ref = digest(raw)
        path = self.objects / ref[7:]
        if not path.exists():
            path.write_bytes(raw)
            path.chmod(0o600)
        return ref

    def sign(self, value, namespace):
        raw = value if isinstance(value, bytes) else encode(value)
        result = self.call("ssh-keygen", "-Y", "sign", "-q", "-f", self.key, "-n", namespace, data=raw)
        self.assertEqual(result.returncode, 0, result.stderr)
        return raw, result.stdout

    def register(self, assertion, required, runner):
        registration = {"id": assertion, "owner": OWNER, "consumer": CONSUMER,
                        "consumerRevision": digest(self.command.read_bytes())[7:], "provider": PROVIDER,
                        "target": TARGET, "assertion": assertion, "assertionRevision": digest(self.command.read_bytes())[7:],
                        "runner": runner, "disclosure": {"audience": ["benchmark-reviewers"], "fields": ["outcome"]}}
        raw, sig = self.sign(registration, "rv-registration-v1")
        envelope = {"document": raw.decode(), "signature": sig.decode()}
        result = self.call(self.rv, "registration", "publish", "--store", self.registry, "--signers", self.signers,
                           data=encode(envelope))
        self.assertEqual(result.returncode, 0, result.stderr)
        return {"registrationIdentity": f"{OWNER}/{CONSUMER}/{assertion}", "registrationRevision": digest(raw)[7:],
                "required": required, "criticality": "unknown", "seed": self.seed, "environment": self.environment,
                "prerequisites": [], "scenario": {"configuration": {"scenario": "catalog"}, "startingConditions": {"state": "fresh"}}}

    def handoff(self, later_delivery=False):
        original = {"action": "synchronize", "repository": {"full_name": PROVIDER}, "number": PR["number"],
                             "pull_request": {"base": {"sha": BASE, "ref": "main", "repo": {"full_name": PROVIDER}},
                                              "head": {"sha": HEAD}}}
        event = self.retain(original)
        prior = {"sequence": 1, "event": self.retain({"action": "opened"}), "base": BASE,
                 "pullRequest": PR | {"head": "c" * 40}, "observedAt": "2024-01-01T03:04:05Z",
                 "mode": "prospective", "eligibility": "eligible"}
        row = prior | {"sequence": 2, "event": event, "pullRequest": PR, "observedAt": self.event_at}
        pair = {"version": 1, "provider": PROVIDER, "event": event, "pullRequest": PR, "base": BASE}
        for side, sha in (("baseline", BASE), ("candidate", HEAD)):
            artifact = self.retain(f"synthetic {side} archive".encode())
            manifest = digest(f"synthetic {side} manifest".encode())
            config = digest(f"synthetic {side} config".encode())
            run = self.retain({"id": 8})
            receipt = self.retain({"run": run, "artifact": artifact, "manifest": manifest, "checkoutSHA": sha,
                                   "completedAt": self.build_at, "sourceRepository": PROVIDER})
            pair[side] = {"artifact": artifact, "manifest": manifest, "config": config,
                          "checkoutSHA": sha, "run": run, "receipt": receipt}
        self.pair = pair
        row["buildReceipt"] = self.retain(pair)
        ledger = {"firstSequence": 1, "throughSequence": 2, "provider": PROVIDER, "consumer": CONSUMER,
                  "ciPolicy": self.retain({"version": 1}), "revisions": [prior, row]}
        cursor = self.retain({"version": 1, "ciPolicy": ledger["ciPolicy"], "afterSequence": 0})
        request = {"base": BASE, "pullRequest": PR, **{side + "SHA256": pair[side]["manifest"][7:]
                                                     for side in ("baseline", "candidate")}}
        build = {"observedAt": self.build_at, "baseline": pair["baseline"]["receipt"], "candidate": pair["candidate"]["receipt"]}
        events = [{"sequence": 1, "event": prior["event"], "delivery": "1", "observedAt": prior["observedAt"], "builds": []},
                  {"sequence": 2, "event": event, "delivery": "2", "observedAt": self.event_at, "builds": [build]}]
        controls = [{"sequence": 1, "event": prior["event"], "gaps": ["missing exact pair"]},
                    {"sequence": 2, "event": event, "gaps": [], "buildReceipt": row["buildReceipt"], "request": request}]
        self.selected = row
        if later_delivery:
            other = prior | {"sequence": 3, "observedAt": self.event_at, "pullRequest": PR | {"number": 124}}
            later_event = self.retain(original | {"action": "reopened"})
            events[1]["builds"] = []
            events.extend([
                {"sequence": 3, "event": other["event"], "delivery": "3", "observedAt": self.event_at, "builds": []},
                {"sequence": 4, "event": later_event, "delivery": "4", "observedAt": self.event_at, "builds": [build]},
            ])
            ledger["revisions"].append(other)
            ledger["throughSequence"] = 3
            controls.append({"sequence": 3, "event": other["event"], "gaps": ["missing exact pair"]})
        through = events[-1]["sequence"]
        source = self.retain({"version": 1, "cursor": cursor, "throughSequence": through, "throughObservedAt": self.build_at,
                              "events": events})
        self.source = source
        self.through = through
        return self.retain({"sourceExport": source, "cursor": cursor, "ledger": ledger,
                            "events": events, "throughSequence": through, "throughObservedAt": self.build_at,
                            "handoff": controls})


    def options(self):
        return ["--objects", self.objects, "--episode", self.episode, "--rv", self.rv]

    def prep(self, *, formats=("fixture/v1",), mode="rehearsal", later_delivery=False,
             provider_max_age=60, prior_build=False, review_prior=False, succeeds=True, env=None):
        checks = [self.register("continuation", True, "argus-catalog-ci"),
                  self.register("single-page", False, "argus-single-page-ci")]
        routes = [{"owner": OWNER, "consumer": CONSUMER, "runner": runner, "command": [str(self.command)],
                   "executable": digest(self.command.read_bytes()), "providerFormat": fmt}
                  for runner, fmt in zip(("argus-catalog-ci", "argus-single-page-ci"), formats)]
        handoff = self.handoff(later_delivery)
        policy = {"handoff": handoff, "target": TARGET, "eligible": checks,
                  "workflow": f"{CONSUMER}/.github/workflows/perfeng-paid.yml@{'e' * 40}",
                  "workerClass": "argus-perfeng-paid", "routes": self.retain(routes)}
        if mode == "paid" and provider_max_age is not None:
            policy["maxProviderObservationAgeSeconds"] = provider_max_age
        if prior_build:
            original = json.loads((self.objects / handoff[7:]).read_bytes())
            prior = original["ledger"]["revisions"][0]
            receipt = self.retain({"build": "earlier verified baseline and candidate"})
            prior["buildReceipt"] = receipt
            original["handoff"][0].update(buildReceipt=receipt, gaps=[])
            policy["handoff"] = self.retain(original)
            if review_prior:
                evidence = self.retain(b"original restricted queue receipt explaining missing enrollment")
                policy["enrollmentGaps"] = [{"sequence": 1, "event": prior["event"], "evidence": evidence,
                                             "reason": "Approved runner queue was unavailable before merge"}]
        self.inputs = self.retain(policy)
        result = self.call("python3", TOOL, "prepare", *self.options(), "--registry", self.registry,
                           "--inputs", self.inputs, "--sequence", "2", "--mode", mode, env=env)
        if not succeeds:
            self.assertNotEqual(result.returncode, 0)
            return result
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads((self.episode / "prepared.json").read_bytes())

    def test_freezes_full_population_and_keeps_earlier_and_optional_route_gaps(self):
        prepared = self.prep()
        self.assertEqual([row["required"] for row in prepared["enrollment"]["eligible"]], [True, False])
        self.assertEqual(prepared["enrollment"]["base"], BASE)
        self.assertEqual(prepared["enrollment"]["candidateSHA256"], self.pair["candidate"]["manifest"][7:])
        self.assertEqual(prepared["enrollment"]["lineage"]["cohort"], "pilot")
        self.assertEqual(prepared["unenrolledGaps"], [{"sequence": 1, "reason": "missing exact pair"}])
        self.assertEqual(prepared["routeGaps"], [{"registrationIdentity": f"{OWNER}/{CONSUMER}/single-page",
                                                  "reason": "reviewed fixture route unavailable"}])
        self.assertEqual(self.episode.stat().st_mode & 0o777, 0o700)

    def signed(self, value):
        raw, sig = self.sign(value, "argus-perfeng-episode-v1")
        return {"document": self.retain(raw), "signature": self.retain(sig)}

    def authorization(self, prepared, *, timestamp=None):
        self.prepared_ref = digest((self.episode / "prepared.json").read_bytes())
        row = self.selected
        timestamp = timestamp or datetime.now(timezone.utc).isoformat()
        provider_state = self.retain({"number": PR["number"], "state": "open", "merged_at": None,
                                      "base": {"sha": BASE, "ref": "main", "repo": {"full_name": PROVIDER}},
                                      "head": {"sha": HEAD}})
        review = self.signed({"prepared": self.prepared_ref, "enrollment": prepared["frozenEnrollment"],
                              "event": row["event"], "buildReceipt": row["buildReceipt"], "approvedAt": timestamp,
                              "providerState": provider_state, "providerObservedAt": timestamp})
        closure = self.signed({"prepared": self.prepared_ref, "ledger": prepared["ledger"],
                               "sourceExport": self.source, "throughSequence": self.through,
                               "closedAt": timestamp})
        return self.retain({"owner": review, "custodian": closure})

    def authorized_options(self, authorization):
        return [*self.options(), "--prepared", self.prepared_ref, "--authorization", authorization,
                "--signers", self.signers]

    def capture(self, authorization, attempt, *, timeout=None):
        inputs = json.loads((self.objects / self.inputs[7:]).read_bytes())
        run = self.signed({"prepared": self.prepared_ref, "authorization": authorization,
                           "workflow": inputs["workflow"], "workerClass": inputs["workerClass"],
                           "runAttempt": f"rehearsal/{attempt}"})
        return self.call("python3", TOOL, "capture", *self.authorized_options(authorization),
                         "--worker", self.retain(run), env=os.environ | {"EPISODE_TEST_SECRET": "hidden"}, timeout=timeout)

    def test_runs_required_and_optional_with_retained_interrupted_retry(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        for attempt in (1, 2):
            result = self.capture(authorization, attempt)
            self.assertEqual(result.returncode, 0, result.stderr)
        first, second = sorted((self.episode / "attempts").iterdir())
        for i in range(1, 3):
            initial = json.loads((first / f"report-{i}.json").read_bytes())
            final = json.loads((second / f"report-{i}.json").read_bytes())
            self.assertEqual(initial["finding"], "unresolved")
            self.assertEqual(len(final["attempts"]), 4)
            self.assertEqual(initial["request"], final["request"])
            self.assertEqual(final["finding"], "passed")
        replay = self.capture(authorization, 2)
        self.assertNotEqual(replay.returncode, 0)
        self.assertEqual(len(list((self.episode / "attempts").iterdir())), 2)

    def test_missing_optional_route_blocks_before_any_capture(self):
        prepared = self.prep()
        result = self.capture(self.authorization(prepared), 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"reviewed route gap", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def finish(self, authorization, out, *extra):
        return self.call("python3", TOOL, "finish", *self.authorized_options(authorization), "--output", out, *extra)

    def test_cost_import_uses_original_receipt_and_keeps_unknown_or_missing_charges(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        self.assertEqual(self.capture(authorization, 1).returncode, 0)
        self.assertEqual(self.capture(authorization, 2).returncode, 0)
        draft = self.root / "draft"
        result = self.finish(authorization, draft)
        self.assertEqual(result.returncode, 0, result.stderr)
        archive = json.loads((draft / "archive.json").read_bytes())
        split = self.call(self.rv, "benchmark", "split", data=encode({"episodes": [archive]}))
        self.assertEqual(split.returncode, 0, split.stderr)
        episode_id = json.loads(split.stdout)["groups"][0]["episodes"][0]["id"]
        owner_receipt = self.retain(b"synthetic CI meter receipt with 1 attributable charge\n")
        policy = json.loads((self.objects / self.inputs[7:]).read_bytes())
        attempt = archive["checks"][0]["report"]["attempts"][0]
        export = {"episode": episode_id, "workflow": policy["workflow"], "workerClass": policy["workerClass"],
                  "source": owner_receipt,
                  "records": [
                      {"kind": "attempt", "recordID": "1", "attemptID": attempt["attemptID"],
                       "producer": attempt["producer"], "paidMilliseconds": 1000},
                      {"kind": "setup", "recordID": "2", "environment": self.environment, "paidMilliseconds": None},
                  ]}
        billing = self.retain(self.signed(export))
        report_set = digest((draft / "reports.json").read_bytes())
        completion = self.retain(self.signed({"prepared": self.prepared_ref, "authorization": authorization,
                                              "reports": report_set, "completedAt": datetime.now(timezone.utc).isoformat()}))
        output = self.root / "reconciled"
        result = self.finish(authorization, output, "--completion", completion, "--billing", billing)
        self.assertEqual(result.returncode, 0, result.stderr)
        reconciliation = json.loads((output / "cost-import.json").read_bytes())
        self.assertEqual(reconciliation["export"]["source"], owner_receipt)
        self.assertTrue(any("cost unknown for setup" in gap for gap in reconciliation["gaps"]))
        self.assertTrue(any("cost missing for attempt" in gap for gap in reconciliation["gaps"]))
        self.assertTrue(any("full-control" in gap for gap in reconciliation["gaps"]))
        self.assertFalse((output / "intake-stream.json").exists())

    def test_build_pair_can_be_observed_on_a_later_delivery_of_the_selected_revision(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"), later_delivery=True)
        self.assertEqual(prepared["sequence"], 2)
        self.assertEqual([gap["sequence"] for gap in prepared["unenrolledGaps"]], [1, 3])
        authorization = self.authorization(prepared)
        result = self.capture(authorization, 1)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_changed_frozen_registry_is_rejected_before_runner_execution(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        frozen = self.episode / "registry" / "index.json"
        frozen.chmod(0o600)
        frozen.write_bytes(frozen.read_bytes() + b" ")
        result = self.capture(authorization, 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"prepared evidence no longer matches", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def capture_paid_attempt(self, authorization, *, head=HEAD, suffix="@main", started=None, clock=None):
        policy = json.loads((self.objects / self.inputs[7:]).read_bytes())
        workflow, sha = policy["workflow"].split("@")
        started = started or datetime.now(timezone.utc).isoformat()
        run = self.retain({"id": 9, "run_attempt": 1, "repository": {"full_name": CONSUMER},
                           "head_sha": sha, "path": ".github/workflows/perfeng-paid.yml" + suffix, "status": "in_progress",
                           "run_started_at": started})
        state = self.retain({"number": PR["number"], "state": "open", "merged_at": None,
                             "base": {"sha": BASE, "ref": "main", "repo": {"full_name": PROVIDER}},
                             "head": {"sha": head}})
        worker = self.retain(self.signed({"prepared": self.prepared_ref, "authorization": authorization,
                                         "workflow": policy["workflow"], "workerClass": policy["workerClass"],
                                         "runAttempt": f"https://github.com/{CONSUMER}/actions/runs/9/attempts/1",
                                         "run": run, "providerState": state, "providerObservedAt": started}))
        env = os.environ | {"GITHUB_REPOSITORY": CONSUMER, "GITHUB_REF": "refs/heads/main",
                            "GITHUB_EVENT_NAME": "workflow_dispatch", "RUNNER_OS": "Linux", "RUNNER_ARCH": "X64",
                            "GITHUB_WORKFLOW_REF": workflow + "@refs/heads/main", "GITHUB_WORKFLOW_SHA": sha,
                            "GITHUB_RUN_ID": "9", "GITHUB_RUN_ATTEMPT": "1",
                            "ARGUS_PERFENG_WORKER_CLASS": policy["workerClass"]}
        env.update(clock or {})
        result = self.call("python3", TOOL, "capture", *self.authorized_options(authorization), "--worker", worker, env=env)
        return authorization, result

    def paid_capture(self, *, head=HEAD, suffix="@main"):
        prepared = self.prep(formats=("oci-archive/v1", "oci-archive/v1"), mode="paid")
        return self.capture_paid_attempt(self.authorization(prepared), head=head, suffix=suffix)

    def test_paid_dispatch_rejects_a_moved_head_before_running_any_route(self):
        _, result = self.paid_capture(head="d" * 40)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"current provider observation", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def test_paid_dispatch_rejects_unreviewed_workflow_path_suffix(self):
        _, result = self.paid_capture(suffix="@refs/heads/other")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"original active CI attempt", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def test_synthetic_paid_dispatch_preserves_source_and_natural_enrollment_for_intake(self):
        authorization, result = self.paid_capture()
        self.assertEqual(result.returncode, 0, result.stderr)
        output = self.root / "paid"
        result = self.finish(authorization, output)
        self.assertEqual(result.returncode, 0, result.stderr)
        stream = json.loads((output / "intake-stream.json").read_bytes())
        self.assertEqual(stream["source"], digest((self.episode / "ledger.json").read_bytes()))
        self.assertEqual(stream["revisions"][0]["reason"], "missing exact pair")
        selected = stream["revisions"][1]
        self.assertEqual(selected["event"], self.selected["event"])
        self.assertEqual(selected["enrollment"]["lineage"]["cohort"], "natural")
        self.assertEqual(len(selected["enrollment"]["observations"]), 2)
        intake_rv = os.environ.get("RV_INTAKE")
        if intake_rv:
            manifest = {"evidenceKind": "synthetic", "streams": [stream]}
            intake = self.call(intake_rv, "benchmark", "intake", data=encode(manifest))
            self.assertEqual(intake.returncode, 0, intake.stderr)
            reconciled = json.loads(intake.stdout)
            self.assertEqual(reconciled["streams"][0]["source"], stream["source"])
            self.assertEqual(len(reconciled["episodes"]), 2)
            self.assertEqual(reconciled["episodes"][1]["event"], selected["event"])
            self.assertTrue(reconciled["episodes"][1]["archive"]["controlComplete"])

    def test_paid_prepare_requires_reviewed_provider_observation_age(self):
        result = self.prep(formats=("oci-archive/v1", "oci-archive/v1"), mode="paid",
                           provider_max_age=None, succeeds=False)
        self.assertIn(b"reviewed provider observation age", result.stderr)

    def test_paid_capture_rejects_an_expired_reviewed_observation(self):
        # The signed observations have valid chronology while the worker's
        # clock makes the most recent one older than the reviewed limit.
        self.root.joinpath("sitecustomize.py").write_text("""
import datetime
import os

class FixedDatetime(datetime.datetime):
    @classmethod
    def now(cls, tz=None):
        return cls(2026, 12, 3, 10, 0, int(os.environ["EPISODE_TEST_CLOCK_SECOND"]), tzinfo=tz)

datetime.datetime = FixedDatetime
""")
        clock = {"PYTHONPATH": str(self.root), "EPISODE_TEST_CLOCK_SECOND": "0"}
        prepared = self.prep(formats=("oci-archive/v1", "oci-archive/v1"), mode="paid", provider_max_age=1,
                             env=os.environ | clock)
        signed_at = "2026-12-03T10:00:01Z"
        authorization = self.authorization(prepared, timestamp=signed_at)
        _, result = self.capture_paid_attempt(authorization, started=signed_at,
                                              clock=clock | {"EPISODE_TEST_CLOCK_SECOND": "3"})
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"provider-open observation expired", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def test_verified_earlier_build_needs_owner_reviewed_enrollment_gap(self):
        result = self.prep(prior_build=True, succeeds=False)
        self.assertIn(b"reviewed enrollment gap", result.stderr)

    def test_verified_earlier_build_keeps_specific_enrollment_gap(self):
        prepared = self.prep(prior_build=True, review_prior=True)
        gap = prepared["unenrolledGaps"][0]
        self.assertEqual(gap["reason"], "Approved runner queue was unavailable before merge")
        self.assertEqual(gap["evidence"], digest(b"original restricted queue receipt explaining missing enrollment"))

    def test_oversize_rv_stdout_terminates_the_process_and_keeps_safe_gaps(self):
        wrapper = self.root / "noisy-rv"
        wrapper.write_text(f"""#!/usr/bin/python3
import os
import sys
import time
if sys.argv[1] == "live":
    sys.stderr.write("private provider diagnostic")
    sys.stderr.flush()
    chunk = b"x" * (1 << 20)
    for _ in range(65):
        sys.stdout.buffer.write(chunk)
    sys.stdout.flush()
    time.sleep(20)
os.execv({str(self.rv)!r}, [{str(self.rv)!r}, *sys.argv[1:]])
""")
        wrapper.chmod(0o700)
        # Registration uses the shim's unmodified delegation to the pinned rv.
        self.rv = wrapper
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        result = self.capture(authorization, 1, timeout=10)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, b"")
        self.assertIn(b"did not return a report", result.stderr)
        self.assertNotIn(b"private provider diagnostic", result.stderr)
        attempt = self.episode / "attempts" / "000001"
        self.assertEqual(json.loads((attempt / "capture.json").read_bytes())["missingReports"], [1, 2])
        self.assertFalse(list(attempt.glob("report-*.json")))
        self.assertEqual(self.finish(authorization, self.root / "partial").returncode, 0)

    def test_recovers_with_unpublished_attempt_and_report(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        attempts = self.episode / "attempts"
        attempts.mkdir(mode=0o700)
        pending = attempts / ".pending-interrupted"
        pending.mkdir(mode=0o700)
        (pending / "run.json").write_bytes(b"{")
        result = self.capture(authorization, 1)
        self.assertEqual(result.returncode, 0, result.stderr)
        recorded = attempts / "000001"
        run_record = (recorded / "run.json").read_bytes()
        (recorded / "report-1.json").rename(recorded / ".pending-report-interrupted")
        (recorded / "capture.json").unlink()
        interrupted = self.root / "interrupted"
        result = self.finish(authorization, interrupted)
        self.assertEqual(result.returncode, 0, result.stderr)
        runs = json.loads((interrupted / "reports.json").read_bytes())["runs"]
        self.assertEqual(len(runs), 1)
        self.assertIsNone(runs[0]["closure"])
        self.assertEqual(len(runs[0]["reports"]), 1)

        result = self.capture(authorization, 2)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((recorded / "run.json").read_bytes(), run_record)
        retry = json.loads((attempts / "000002" / "report-1.json").read_bytes())
        self.assertEqual(len(retry["attempts"]), 4)

    def test_finish_leaves_original_output_unchanged(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        output = self.root / "prepared-output"
        result = self.finish(authorization, output)
        self.assertEqual(result.returncode, 0, result.stderr)
        originals = {path.name: path.read_bytes() for path in output.iterdir()}
        self.assertNotEqual(self.finish(authorization, output).returncode, 0)
        self.assertEqual({path.name: path.read_bytes() for path in output.iterdir()}, originals)

    def test_group_writable_signers_cannot_authorize_capture(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        self.signers.chmod(0o660)
        result = self.capture(authorization, 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"expected independent allowed signers", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())

    def test_changed_seed_blocks_all_routes_before_dispatch(self):
        prepared = self.prep(formats=("fixture/v1", "fixture/v1"))
        authorization = self.authorization(prepared)
        (self.objects / self.seed[7:]).write_bytes(b"changed seed")
        result = self.capture(authorization, 1)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"retained evidence digest mismatch", result.stderr)
        self.assertFalse((self.episode / "attempts").exists())


if __name__ == "__main__":
    unittest.main()
