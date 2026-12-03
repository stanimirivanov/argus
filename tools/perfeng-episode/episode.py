"""Prepare and retain a restricted Perfeng → Argus paired control.

Release Verification owns registration, M2 comparison, archive and cost
validation. Perfeng's reviewed handoff owns source enumeration and OCI receipt
validation. This entry point binds those inputs to the Argus operator's review.
"""

import argparse
import base64
from contextlib import contextmanager
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import selectors
import signal
import stat
import subprocess
import tempfile
import time
from datetime import datetime, timezone

PROVIDER = "stanimirivanov/perfeng-control-plane"
CONSUMER = "stanimirivanov/argus"
CONTINUATION = f"stanimirivanov/{CONSUMER}/continuation"
WORKFLOW = re.compile(rf"{CONSUMER}/\.github/workflows/[a-zA-Z0-9_.-]+\.ya?ml@[0-9a-f]{{40}}")
PILOT_EXE = "6d8485f34acae318b39598015b2acbcc433f88e93df2df1ea4e0b8beecb81329"
MAX_DOCUMENT = 64 << 20


class Invalid(Exception):
    """Report a safe diagnostic without disclosing retained evidence."""


def require(condition, reason):
    if not condition:
        raise Invalid(reason)


def digest(raw):
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def encode(value):
    return json.dumps(value, sort_keys=True, indent=2, allow_nan=False).encode() + b"\n"


def unique_pairs(items):
    result = {}
    for key, value in items:
        require(key not in result, "duplicate JSON key in retained evidence")
        result[key] = value
    return result


def no_constant(_):
    raise Invalid("nonfinite JSON value in retained evidence")


def decode(raw):
    require(len(raw) <= MAX_DOCUMENT, "retained evidence exceeds the document size limit")
    return json.loads(raw, object_pairs_hook=unique_pairs, parse_constant=no_constant)


def stamp(raw):
    require(isinstance(raw, str) and re.fullmatch(
        r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?(?:Z|[+-][0-9]{2}:[0-9]{2})", raw),
        "expected an RFC 3339 timestamp")
    return datetime.fromisoformat(raw.replace("Z", "+00:00"))


def now():
    return datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")


def private(path, directory=False):
    mode = path.lstat().st_mode
    file_type = stat.S_ISDIR if directory else stat.S_ISREG
    require(file_type(mode) and mode & 0o077 == 0, "expected private, nonsymlinked evidence")
    return path


def read(path):
    with private(path).open("rb") as stream:
        raw = stream.read(MAX_DOCUMENT + 1)
    require(len(raw) <= MAX_DOCUMENT, "retained evidence exceeds the document size limit")
    return raw


def file_digest(path):
    with path.open("rb") as stream:
        return "sha256:" + hashlib.file_digest(stream, "sha256").hexdigest()


def sync_directory(path):
    fd = os.open(path, os.O_DIRECTORY | os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def retain(path, raw):
    # Publish only complete originals, and reject existing destination files.
    with tempfile.NamedTemporaryFile(prefix=".pending-", dir=path.parent) as stream:
        stream.write(raw)
        stream.flush()
        os.fsync(stream.fileno())
        os.link(stream.name, path)
        sync_directory(path.parent)


@contextmanager
def publish_directory(path):
    require(not os.path.lexists(path), "retained output already exists")
    with tempfile.TemporaryDirectory(prefix=".pending-", dir=path.parent) as temporary:
        stage = Path(temporary)
        yield stage
        require(not os.path.lexists(path), "retained output already exists")
        # A concurrent publication has a nonempty directory, which rename
        # cannot replace even if it won the race after the existence check.
        stage.rename(path)
        sync_directory(path.parent)


def committed_attempts(attempts):
    return sorted(path for path in attempts.iterdir() if not path.name.startswith(".pending-"))


class Evidence:
    """Verify content-addressed originals before passing bytes to an adapter."""

    def __init__(self, path):
        self.path = private(path, directory=True).absolute()

    def file(self, ref):
        require(isinstance(ref, str) and re.fullmatch("sha256:[0-9a-f]{64}", ref),
                "expected an immutable evidence digest")
        return private(self.path / ref[7:])

    def raw(self, ref):
        raw = read(self.file(ref))
        require(digest(raw) == ref, "retained evidence digest mismatch")
        return raw

    def document(self, ref):
        return decode(self.raw(ref))


def rv(args, data, *operation, cwd=None, variables=None, lock=None):
    command = [str(args.rv.absolute()), *map(str, operation)]
    # Only route inputs enter the child environment. Runner credentials and
    # state belong to the approved isolated route, not to the evidence host.
    env = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C", "TZ": "UTC", **(variables or {})}
    deadline = time.monotonic() + 150
    # Keep the attempt lock while a live child can still commit deliveries,
    # including when the capture process ends before the child.
    inherited = () if lock is None else (lock.fileno(),)
    with tempfile.TemporaryFile() as request:
        request.write(data)
        request.seek(0)
        with (
            subprocess.Popen(command, stdin=request, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
                             env=env, cwd=cwd, start_new_session=True, pass_fds=inherited) as process,
            selectors.DefaultSelector() as selector,
        ):
            selector.register(process.stdout, selectors.EVENT_READ)
            result = bytearray()
            try:
                while True:
                    remaining = deadline - time.monotonic()
                    require(remaining > 0 and selector.select(remaining), "Release Verification timed out")
                    chunk = os.read(process.stdout.fileno(), min(1 << 20, MAX_DOCUMENT + 1 - len(result)))
                    if not chunk:
                        break
                    result.extend(chunk)
                    require(len(result) <= MAX_DOCUMENT, "Release Verification exceeded the document size limit")
                require(process.wait(timeout=max(0, deadline - time.monotonic())) == 0,
                        "Release Verification rejected the private inputs")
            except (Invalid, OSError, subprocess.TimeoutExpired):
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                raise
    return bytes(result)


def cohort(mode):
    return "natural" if mode == "paid" else "pilot"


def exact_pair(objects, handoff, row, control):
    require(not control["gaps"] and row["buildReceipt"] == control["buildReceipt"],
            "the selected build pair has an unresolved provider gap")
    original = objects.document(row["event"])
    request = control["request"]
    require(original["repository"]["full_name"] == PROVIDER and original["number"] == row["pullRequest"]["number"]
            and matches_revision(original["pull_request"], row)
            and request["base"] == row["base"] and request["pullRequest"] == row["pullRequest"],
            "provider event differs from the requested revision")
    pair = objects.document(row["buildReceipt"])
    require(pair["version"] == 1 and pair["provider"] == PROVIDER and pair["event"] == row["event"]
            and pair["base"] == row["base"] and pair["pullRequest"] == row["pullRequest"],
            "paired build receipt differs from the original provider event")
    for side, checkout in (("baseline", row["base"]), ("candidate", row["pullRequest"]["head"])):
        build = pair[side]
        receipt = objects.document(build["receipt"])
        require(receipt["sourceRepository"] == PROVIDER and receipt["checkoutSHA"] == build["checkoutSHA"] == checkout
                and all(receipt[key] == build[key] for key in ("run", "artifact", "manifest"))
                and request[side + "SHA256"] == build["manifest"][7:]
                and re.fullmatch("sha256:[0-9a-f]{64}", build["config"]),
                "original build receipt differs from the requested OCI identity")
        objects.raw(build["run"])
        require(file_digest(objects.file(build["artifact"])) == build["artifact"], "OCI archive digest mismatch")
    source = objects.document(handoff["sourceExport"])
    cursor = objects.document(handoff["cursor"])
    ledger = handoff["ledger"]
    objects.raw(ledger["ciPolicy"])
    end = source["events"][-1]
    require(source["cursor"] == handoff["cursor"] and cursor["ciPolicy"] == ledger["ciPolicy"]
            and end["sequence"] == source["throughSequence"] == handoff["throughSequence"]
            and source["throughObservedAt"] == handoff["throughObservedAt"],
            "source did not retain the approved closure boundary")
    closing = objects.document(end["event"])
    require(closing["repository"]["full_name"] == PROVIDER and closing["number"] == row["pullRequest"]["number"]
            and matches_revision(closing["pull_request"], row),
            "source closure event differs from the approved original revision")
    observations = []
    for item in source["events"]:
        for build in item["builds"]:
            if all(build[side] == pair[side]["receipt"] for side in ("baseline", "candidate")):
                origin = objects.document(item["event"])
                require(origin["repository"]["full_name"] == PROVIDER and origin["number"] == row["pullRequest"]["number"]
                        and matches_revision(origin["pull_request"], row),
                        "original build pair was recorded for a different revision")
                observations.append(stamp(build["observedAt"]))
    require(observations and stamp(row["observedAt"]) <= min(observations) <= stamp(source["throughObservedAt"]),
            "original source omits the verified build pair observation")
    require(all(stamp(objects.document(pair[side]["receipt"])["completedAt"]) <= min(observations)
                for side in ("baseline", "candidate")), "source predates the original build receipts")


def matches_revision(pull, row):
    return (pull["base"]["sha"] == row["base"] and pull["head"]["sha"] == row["pullRequest"]["head"]
            and pull["base"]["ref"] == "main" and pull["base"]["repo"]["full_name"] == PROVIDER)


def selected_pair(handoff, sequence):
    row = next((r for r in handoff["ledger"]["revisions"] if r["sequence"] == sequence), None)
    control = next((c for c in handoff["handoff"] if c["sequence"] == sequence), None)
    require(row is not None and control is not None and row["mode"] == "prospective",
            "expected a selected eligible prospective revision")
    return row, control


def select_revision(objects, handoff, sequence, reviewed_gaps):
    ledger = handoff["ledger"]
    revisions = ledger["revisions"]
    require(ledger["provider"] == PROVIDER and ledger["consumer"] == CONSUMER and revisions
            and all(r["sequence"] == index for index, r in enumerate(revisions, ledger["firstSequence"]))
            and revisions[-1]["sequence"] == ledger["throughSequence"],
            "ledger must retain all consecutive source revisions")
    expected = [r for r in revisions if r["eligibility"] == "eligible"]
    controls = handoff["handoff"]
    require([r["sequence"] for r in expected] == [c["sequence"] for c in controls]
            and all(r["event"] == c["event"] for r, c in zip(expected, controls)),
            "producer handoff does not account for every eligible ledger row")
    row, control = selected_pair(handoff, sequence)
    exact_pair(objects, handoff, row, control)
    reviewed = {gap["sequence"]: gap for gap in reviewed_gaps}
    require(len(reviewed) == len(reviewed_gaps), "duplicate reviewed enrollment gap")
    gaps = []
    for other_row, other in zip(expected, controls):
        other_sequence = other["sequence"]
        if other_sequence == sequence:
            continue
        if other["gaps"]:
            gaps.append({"sequence": other_sequence, "reason": "; ".join(other["gaps"])})
            continue
        gap = reviewed.pop(other_sequence, None)
        require(gap is not None and gap["event"] == other["event"] and gap["reason"].strip()
                and other_row["buildReceipt"] == other["buildReceipt"],
                "verified eligible builds without enrollment require a reviewed enrollment gap for the original event")
        objects.raw(other_row["buildReceipt"])
        objects.raw(gap["evidence"])
        gaps.append({"sequence": other_sequence, "reason": gap["reason"], "evidence": gap["evidence"]})
    require(not reviewed, "reviewed enrollment gap does not correspond to an unenrolled verified pair")
    return row, control["request"], gaps


def identity(receipt):
    registration = receipt["registration"]
    return "/".join([receipt.get("originalOwner", registration["owner"]), registration["consumer"], registration["id"]])


def route_key(registration):
    return tuple(registration[key] for key in ("owner", "consumer", "runner"))


def check_policy(objects, policy, snapshot, mode):
    reviewed = {row["registrationIdentity"]: row for row in policy["eligible"]}
    population = {identity(item): item for item in snapshot["obligations"]}
    require(len(reviewed) == len(policy["eligible"]) and reviewed.keys() == population.keys()
            and CONTINUATION in population,
            "complete trusted discovery differs from the reviewed policy")
    require(all(item["registration"]["consumer"] == CONSUMER for item in population.values()),
            "trusted discovery contains a consumer outside the reviewed pair")
    routes = {}
    for route in objects.document(policy["routes"]):
        key = route_key(route)
        require(key not in routes, "duplicate reviewed runner route")
        routes[key] = route
    checks, usable, gaps = [], {}, []
    for name, receipt in population.items():
        review = dict(reviewed[name])
        registration = receipt["registration"]
        require(review.pop("registrationRevision") == receipt["registrationRevision"],
                "a registration pin changed and requires owner reapproval")
        for field in ("environment", "seed"):
            objects.raw(review[field])
        checks.append(review)
        key = route_key(registration)
        route = routes.get(key)
        expected_format = "oci-archive/v1" if mode == "paid" else "fixture/v1"
        if (route is None or route["providerFormat"] != expected_format or
                (mode == "paid" and registration["assertionRevision"] == PILOT_EXE)):
            route_label = "OCI" if mode == "paid" else "fixture"
            gaps.append({"registrationIdentity": name, "reason": f"reviewed {route_label} route unavailable"})
            continue
        command = route["command"]
        require(isinstance(command, list) and command and all(isinstance(s, str) and s for s in command)
                and Path(command[0]).is_absolute(), "an approved route must use a fixed absolute command")
        require(route["executable"] == "sha256:" + registration["assertionRevision"]
                == "sha256:" + registration["consumerRevision"],
                "route executable differs from the reviewed consumer or assertion")
        usable[key] = {field: route[field] for field in ("owner", "consumer", "runner", "command")}
    return checks, list(usable.values()), gaps


def discover(args, registry, target, request):
    return rv(args, encode(request), "registration", "discover", "--store", registry,
              "--provider", PROVIDER, "--target", target)


def prepare(args, objects):
    policy = objects.document(args.inputs)
    require(WORKFLOW.fullmatch(policy["workflow"]) and policy["workerClass"].strip(),
            "expected one exact reviewed Argus workflow and worker class")
    if args.mode == "paid":
        max_age = policy.get("maxProviderObservationAgeSeconds")
        require(type(max_age) is int and max_age > 0, "paid inputs require a positive reviewed provider observation age")
    handoff = objects.document(policy["handoff"])
    row, request, unenrolled_gaps = select_revision(objects, handoff, args.sequence, policy.get("enrollmentGaps", []))
    registry = private(args.registry, directory=True)
    require(not args.episode.exists(), "episode directory already exists")
    args.episode.mkdir(mode=0o700)
    frozen_registry = args.episode / "registry"
    frozen_registry.mkdir(mode=0o700)
    registry_bytes = read(registry / "index.json")
    retain(frozen_registry / "index.json", registry_bytes)
    (frozen_registry / "index.json").chmod(0o400)
    discovery = discover(args, frozen_registry, policy["target"], request["pullRequest"])
    snapshot = decode(discovery)
    require(snapshot["provider"] == PROVIDER and snapshot["target"] == policy["target"]
            and snapshot["pullRequest"] == request["pullRequest"], "discovery returned a different scope")
    checks, routes, route_gaps = check_policy(objects, policy, snapshot, args.mode)
    prepared_at = now()
    require(stamp(handoff["throughObservedAt"]) <= stamp(prepared_at), "provider source is from the future")
    lineage = {"cohort": cohort(args.mode), "enrolledAt": prepared_at}
    if row.get("linkedPullRequests"):
        lineage["linkedPullRequests"] = row["linkedPullRequests"]
    enrollment = {**request, "lineage": lineage, "snapshot": snapshot, "eligible": checks}
    rv(args, encode({**enrollment, "observations": []}), "benchmark", "archive")
    ledger = encode(handoff["ledger"])
    routes_raw = encode(routes)
    frozen = encode(enrollment)
    prepared = {"frozenEnrollment": digest(frozen), "mode": args.mode, "inputs": args.inputs, "sequence": args.sequence,
                "enrollment": enrollment, "unenrolledGaps": unenrolled_gaps, "routeGaps": route_gaps,
                "registry": digest(registry_bytes), "discovery": digest(discovery), "ledger": digest(ledger),
                "routes": digest(routes_raw), "rv": file_digest(args.rv)}
    retain(args.episode / "discovery.json", discovery)
    retain(args.episode / "routes.json", routes_raw)
    retain(args.episode / "ledger.json", ledger)
    retain(args.episode / "frozen-enrollment.json", frozen)
    retain(args.episode / "prepared.json", encode(prepared))

def assert_digest(path, ref):
    raw = read(path)
    require(digest(raw) == ref, "prepared evidence no longer matches the original freeze")
    return raw


def verify_signed(objects, signers, principal, envelope):
    raw = objects.raw(envelope["document"])
    with tempfile.NamedTemporaryFile() as signature:
        signature.write(objects.raw(envelope["signature"]))
        signature.flush()
        result = subprocess.run(
            ["/usr/bin/ssh-keygen", "-Y", "verify", "-f", signers, "-I", principal,
             "-n", "argus-perfeng-episode-v1", "-s", signature.name],
            input=raw, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False, timeout=15)
    require(result.returncode == 0, "required owner, custodian or worker signature is invalid")
    return decode(raw)


def authorize(args, objects):
    private(args.episode, directory=True)
    signers_mode = args.signers.lstat().st_mode
    require(stat.S_ISREG(signers_mode) and not signers_mode & 0o022,
            "expected independent allowed signers with no group or world write access")
    prepared = decode(assert_digest(args.episode / "prepared.json", args.prepared))
    require(file_digest(args.rv) == prepared["rv"], "reviewed Release Verification executable changed")
    policy = objects.document(prepared["inputs"])
    handoff = objects.document(policy["handoff"])
    enrollment = decode(assert_digest(args.episode / "frozen-enrollment.json", prepared["frozenEnrollment"]))
    require(enrollment == prepared["enrollment"], "frozen enrollment differs from the original review")
    assert_digest(args.episode / "ledger.json", prepared["ledger"])
    for gap in prepared["unenrolledGaps"]:
        if "evidence" in gap:
            objects.raw(gap["evidence"])
    row, _ = selected_pair(handoff, prepared["sequence"])
    authorization = objects.document(args.authorization)
    approval = verify_signed(objects, args.signers, "argus-perfeng-owner", authorization["owner"])
    closure = verify_signed(objects, args.signers, "argus-perfeng-custodian", authorization["custodian"])
    require(approval["prepared"] == closure["prepared"] == args.prepared
            and approval["enrollment"] == prepared["frozenEnrollment"]
            and approval["event"] == row["event"] and approval["buildReceipt"] == row["buildReceipt"]
            and closure["ledger"] == prepared["ledger"] and closure["sourceExport"] == handoff["sourceExport"]
            and closure["throughSequence"] == handoff["throughSequence"],
            "approval or custody differs from the exact frozen episode")
    require(stamp(enrollment["lineage"]["enrolledAt"]) <= stamp(approval["approvedAt"])
            <= stamp(approval["providerObservedAt"]) <= stamp(closure["closedAt"]) <= stamp(now()),
            "expected closure after original approval and provider observation")
    state = objects.document(approval["providerState"])
    require(provider_open(state, row), "original provider observation does not show the approved exact revision open")
    return prepared, policy, handoff, row, closure


def provider_open(state, row):
    return (state["number"] == row["pullRequest"]["number"] and state["state"] == "open"
            and state["merged_at"] is None and matches_revision(state, row))


def worker_attempt(args, objects, prepared, policy, row, closure):
    worker = verify_signed(objects, args.signers, "argus-perfeng-worker", objects.document(args.worker))
    require(worker["prepared"] == args.prepared and worker["authorization"] == args.authorization
            and worker["workflow"] == policy["workflow"] and worker["workerClass"] == policy["workerClass"],
            "attempt differs from the reviewed episode, workflow or worker class")
    attempt = worker["runAttempt"]
    if prepared["mode"] == "rehearsal":
        require(re.fullmatch(r"rehearsal/[1-9][0-9]*", attempt), "expected a rehearsal run identity")
        return attempt, None
    env = os.environ
    workflow = env["GITHUB_WORKFLOW_REF"].removesuffix("@refs/heads/main") + "@" + env["GITHUB_WORKFLOW_SHA"]
    require(env["GITHUB_REPOSITORY"] == CONSUMER and env["GITHUB_REF"] == "refs/heads/main"
            and env["GITHUB_EVENT_NAME"] == "workflow_dispatch" and env["RUNNER_OS"] == "Linux"
            and env["RUNNER_ARCH"] == "X64" and env["ARGUS_PERFENG_WORKER_CLASS"] == policy["workerClass"]
            and workflow == policy["workflow"], "worker runtime does not match the authorized workflow")
    run, retry = env["GITHUB_RUN_ID"], env["GITHUB_RUN_ATTEMPT"]
    require(all(re.fullmatch(r"[1-9][0-9]*", value) for value in (run, retry))
            and attempt == f"https://github.com/{CONSUMER}/actions/runs/{run}/attempts/{retry}",
            "worker authorization does not match the current CI run attempt")
    original_run = objects.document(worker["run"])
    filename = policy["workflow"].split("/", 2)[2].split("@")[0]
    require(original_run["id"] == int(run) and original_run["run_attempt"] == int(retry)
            and original_run["repository"]["full_name"] == CONSUMER and original_run["head_sha"] == env["GITHUB_WORKFLOW_SHA"]
            and original_run["path"] in (filename, filename + "@main", filename + "@refs/heads/main")
            and original_run["status"] == "in_progress", "worker approval omits the original active CI attempt")
    observed_at = stamp(worker["providerObservedAt"])
    require(max(stamp(original_run["run_started_at"]), stamp(closure["closedAt"])) <= observed_at <= stamp(now())
            and provider_open(objects.document(worker["providerState"]), row),
            "current provider observation does not show the approved exact revision open")
    return attempt, observed_at


def require_fresh(policy, observed_at):
    if observed_at is not None:
        age = (datetime.now(timezone.utc) - observed_at).total_seconds()
        require(0 <= age <= policy["maxProviderObservationAgeSeconds"],
                "provider-open observation expired under the reviewed age limit")


def stage_objects(objects, enrollment, row, stage):
    receipt = row["buildReceipt"]
    pair = objects.document(receipt)
    refs = {receipt}
    for check in enrollment["eligible"]:
        refs.update((check["seed"], check["environment"]))
    for ref in refs:
        path = stage / ref[7:]
        retain(path, objects.raw(ref))
        path.chmod(0o400)
    for side in ("baseline", "candidate"):
        ref = pair[side]["artifact"]
        path = stage / ref[7:]
        if path.exists():
            continue
        checksum = hashlib.sha256()
        with objects.file(ref).open("rb") as source, path.open("xb") as target:
            for chunk in iter(lambda: source.read(1 << 20), b""):
                checksum.update(chunk)
                target.write(chunk)
        require("sha256:" + checksum.hexdigest() == ref, "OCI archive digest mismatch")
        path.chmod(0o400)
    return pair


def capture(args, objects):
    prepared, policy, handoff, row, closure = authorize(args, objects)
    require(not prepared["routeGaps"], "reviewed route gap blocks full paired control")
    enrollment = prepared["enrollment"]
    registry = private(args.episode / "registry", directory=True)
    routes_path = args.episode / "routes.json"
    assert_digest(registry / "index.json", prepared["registry"])
    routes = decode(assert_digest(routes_path, prepared["routes"]))
    expected = assert_digest(args.episode / "discovery.json", prepared["discovery"])
    require(discover(args, registry, policy["target"], enrollment["pullRequest"]) == expected,
            "trusted discovery no longer matches the complete frozen population")
    _, control = selected_pair(handoff, prepared["sequence"])
    exact_pair(objects, handoff, row, control)
    approved_routes = {route_key(route): route for route in objects.document(policy["routes"])}
    for route in routes:
        executable = Path(route["command"][0])
        require(stat.S_ISREG(executable.lstat().st_mode) and os.access(executable, os.X_OK)
                and file_digest(executable) == approved_routes[route_key(route)]["executable"],
                "reviewed route executable changed or is unavailable")
    with tempfile.TemporaryDirectory(prefix=".inputs-", dir=args.episode) as staged:
        stage = Path(staged)
        pair = stage_objects(objects, enrollment, row, stage)
        attempt, observed_at = worker_attempt(args, objects, prepared, policy, row, closure)
        require_fresh(policy, observed_at)
        capture_attempt(args, prepared, policy, row, stage, pair, attempt, observed_at)


def capture_attempt(args, prepared, policy, row, stage, pair, attempt, observed_at):
    attempts = args.episode / "attempts"
    evidence = args.episode / "live"
    for path in (attempts, evidence):
        path.mkdir(mode=0o700, exist_ok=True)
        private(path, directory=True)
    with (args.episode / ".run.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        history = committed_attempts(attempts)
        require(attempt not in {decode(read(private(path, directory=True) / "run.json"))["runAttempt"] for path in history},
                "this immutable run attempt was already recorded")
        output = attempts / f"{len(history) + 1:06d}"
        with publish_directory(output) as pending:
            retain(pending / "run.json", encode({"worker": args.worker, "runAttempt": attempt,
                                                "authorization": args.authorization, "startedAt": now()}))
        capture_checks(args, prepared, policy, row, output, evidence, stage, pair, attempt, observed_at, lock)


def prerequisite_order(checks):
    remaining = {row["registrationIdentity"]: row for row in checks}
    while remaining:
        ready = [row for row in remaining.values() if not (remaining.keys() & set(row["prerequisites"]))]
        require(ready, "frozen checks contain an invalid prerequisite cycle")
        for row in ready:
            del remaining[row["registrationIdentity"]]
            yield row


def capture_checks(args, prepared, policy, row, output, evidence, stage, pair, attempt, observed_at, lock):
    enrollment = prepared["enrollment"]
    registry = args.episode / "registry"
    receipt = row["buildReceipt"]
    inputs = {
        "ARGUS_PERFENG_BUILD_RECEIPT": str(stage / receipt[7:]),
        "ARGUS_PERFENG_BASELINE_ARCHIVE": str(stage / pair["baseline"]["artifact"][7:]),
        "ARGUS_PERFENG_CANDIDATE_ARCHIVE": str(stage / pair["candidate"]["artifact"][7:]),
        "ARGUS_PERFENG_RUN_ATTEMPT": attempt,
    }
    receipts = paired_receipts(enrollment)
    failures = []
    for index, check in enumerate(prerequisite_order(enrollment["eligible"]), 1):
        key = check["registrationIdentity"]
        request = {k: enrollment[k] for k in ("pullRequest", "base", "baselineSHA256", "candidateSHA256")}
        request.update(registrationIdentity=key, scenario=check["scenario"])
        variables = {**inputs, "ARGUS_PERFENG_SEED": str(stage / check["seed"][7:]),
                     "ARGUS_PERFENG_ENVIRONMENT": str(stage / check["environment"][7:])}
        work = output / f"check-{index}"
        work.mkdir(mode=0o700)
        variables["ARGUS_PERFENG_IMAGE_EVIDENCE"] = str(work / "images.json")
        # rv live resolves the receipt from this same frozen registry copy.
        assert_digest(registry / "index.json", prepared["registry"])
        assert_digest(args.episode / "routes.json", prepared["routes"])
        require_fresh(policy, observed_at)
        try:
            report = rv(args, encode(request), "live", "--store", registry, "--provider", PROVIDER,
                        "--target", policy["target"], "--routes", args.episode / "routes.json",
                        "--evidence", evidence, cwd=work, variables=variables, lock=lock)
            parsed = decode(report)
            require(isinstance(parsed["request"], dict) and isinstance(parsed["attempts"], list),
                    "Release Verification returned an invalid report")
            retain(output / f"report-{index}.json", report)
            require(report_matches(parsed, enrollment, check, receipts[key]),
                    "returned request differs from the frozen episode")
            if prepared["mode"] == "paid":
                require(images_match(parsed, image_proofs(output.parent, index, pair)),
                        "completed OCI attempt has no matching loaded image evidence")
        except (Invalid, OSError, ValueError, KeyError, TypeError, subprocess.TimeoutExpired):
            failures.append(index)
    retain(output / "capture.json", encode({"finishedAt": now(), "missingReports": failures}))
    require(not failures, "one or more checks did not return a report for the frozen request")

def paired_receipts(enrollment):
    return {identity(item): {k: v for k, v in item.items() if k != "status"}
            for item in enrollment["snapshot"]["obligations"]}


def image_proofs(attempts, check, pair):
    proofs, conflicts, digests = {}, set(), set()
    for attempt in committed_attempts(attempts):
        path = attempt / f"check-{check}" / "images.json"
        if not path.exists():
            continue
        try:
            raw = read(path)
            digests.add(digest(raw))
            images = decode(raw)["images"]
            require(isinstance(images, list), "expected an array of image evidence")
            parsed = []
            for image in images:
                pin = pair[image["side"]]
                key = (image["producer"], image["attemptID"], image["side"])
                require(all(isinstance(part, str) for part in key), "expected image evidence identity")
                matches = (image["os"] == "linux" and image["architecture"] == "amd64"
                           and all(image[field] == pin[field] for field in ("artifact", "manifest", "config")))
                parsed.append((key, image, matches))
        except (Invalid, OSError, AttributeError, KeyError, TypeError, ValueError, RecursionError):
            # An interrupted route can leave a partial image record. Valid
            # originals still contribute evidence and conflicts across retries.
            continue
        for key, image, matches in parsed:
            previous = proofs.setdefault(key, image)
            if not matches or previous != image:
                conflicts.add(key)
    return {key: proof for key, proof in proofs.items() if key not in conflicts}, sorted(digests)


def images_match(report, proofs_and_digests):
    proofs, _ = proofs_and_digests
    return all((a["producer"], a["attemptID"], a["side"]) in proofs
               for a in report["attempts"] if a["outcome"] != "interrupted")


def report_matches(report, enrollment, check, receipt):
    expected = {key: enrollment[key] for key in ("pullRequest", "base", "baselineSHA256", "candidateSHA256")}
    expected.update(registrationIdentity=check["registrationIdentity"], scenario=check["scenario"],
                    snapshotRevision=enrollment["snapshot"]["snapshotRevision"], receipt=receipt)
    return {k: v for k, v in report["request"].items() if k != "requestID"} == expected


def capture_history(args, objects, prepared, policy, pair):
    attempts = args.episode / "attempts"
    if not attempts.exists():
        return [], [], []
    private(attempts, directory=True)
    enrollment = prepared["enrollment"]
    receipts = paired_receipts(enrollment)
    latest, history, completed = {}, [], []
    checks = list(prerequisite_order(enrollment["eligible"]))
    proofs = {index: image_proofs(attempts, index, pair) for index in range(1, len(checks) + 1)} if prepared["mode"] == "paid" else {}
    for attempt in committed_attempts(attempts):
        private(attempt, directory=True)
        run = decode(read(attempt / "run.json"))
        worker_ref = run["worker"]
        worker = verify_signed(objects, args.signers, "argus-perfeng-worker", objects.document(worker_ref))
        require(run["authorization"] == worker["authorization"] == args.authorization
                and worker["prepared"] == args.prepared and worker["runAttempt"] == run["runAttempt"]
                and worker["workflow"] == policy["workflow"] and worker["workerClass"] == policy["workerClass"],
                "retained attempt does not match the reviewed episode")
        files = []
        capture = attempt / "capture.json"
        if capture.exists():
            capture_raw = read(capture)
            record = decode(capture_raw)
            completed.append(stamp(record["finishedAt"]))
            summary = digest(capture_raw)
        else:
            summary = None
        for index, check in enumerate(checks, 1):
            key = check["registrationIdentity"]
            path = attempt / f"report-{index}.json"
            if not path.exists():
                continue
            raw = read(path)
            parsed = decode(raw)
            usable = report_matches(parsed, enrollment, check, receipts[key])
            file = {"registrationIdentity": key, "sha256": digest(raw), "matchesFreeze": usable}
            if index in proofs:
                file["imageEvidence"] = proofs[index][1]
                file["matchesImages"] = images_match(parsed, proofs[index])
                usable = usable and file["matchesImages"]
            latest[key] = parsed if usable else None
            files.append(file)
        history.append({"run": run, "closure": summary, "reports": files})
    observations = [{"report": latest[key]} for key in (c["registrationIdentity"] for c in checks) if latest.get(key)]
    return observations, history, completed


def build_stream(ledger, raw, prepared, policy, source, approval, export):
    revisions = [dict(row) for row in ledger["revisions"]]
    by_sequence = {row["sequence"]: row for row in revisions}
    for gap in prepared["unenrolledGaps"]:
        reason = gap["reason"]
        if "evidence" in gap:
            reason += f" (original evidence {gap['evidence']})"
        by_sequence[gap["sequence"]]["reason"] = reason
    selected = by_sequence[prepared["sequence"]]
    selected.pop("linkedPullRequests", None)  # rv expects archived links in lineage.
    selected["enrollment"] = source
    selected["enrollmentReview"] = approval
    if export is not None:
        selected["paidExport"] = export
    return {**ledger, "revisions": revisions, "source": prepared["ledger"],
            "sourceLedger": base64.b64encode(raw).decode(), "workflow": policy["workflow"],
            "workerClass": policy["workerClass"]}


def finish(args, objects):
    prepared, policy, handoff, row, _ = authorize(args, objects)
    with (args.episode / ".run.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_SH | fcntl.LOCK_NB)
        pair = objects.document(row["buildReceipt"])
        observations, runs, finished = capture_history(args, objects, prepared, policy, pair)
    reports = encode({"prepared": args.prepared, "runs": runs})
    source = {**prepared["enrollment"], "observations": observations}
    if args.completion:
        completion = verify_signed(objects, args.signers, "argus-perfeng-worker", objects.document(args.completion))
        require(completion["prepared"] == args.prepared and completion["authorization"] == args.authorization
                and completion["reports"] == digest(reports) and finished
                and max(finished) <= stamp(completion["completedAt"]) <= stamp(now()),
                "completion does not match the exact retained reports and runs")
        source["completedAt"] = completion["completedAt"]
    raw_archive = rv(args, encode(source), "benchmark", "archive")
    archive = decode(raw_archive)
    require(not args.completion or archive["controlComplete"], "a partial control cannot have trusted completion")
    export, imported = None, None
    if args.billing:
        export = verify_signed(objects, args.signers, "argus-perfeng-billing", objects.document(args.billing))
        objects.raw(export["source"])  # Original meter bytes, never elapsed job duration.
        imported = rv(args, encode({"archive": archive, "workflow": policy["workflow"],
                                    "workerClass": policy["workerClass"], "export": export}),
                      "benchmark", "import-costs")
    with publish_directory(args.output) as output:
        retain(output / "reports.json", reports)
        retain(output / "enrollment.json", encode(source))
        retain(output / "archive.json", raw_archive)
        if imported is not None:
            retain(output / "cost-import.json", imported)
        status = {"mode": prepared["mode"], "prepared": args.prepared, "authorization": args.authorization,
                  "completion": args.completion, "billing": args.billing, "routeGaps": prepared["routeGaps"],
                  "controlComplete": archive["controlComplete"] and args.completion is not None,
                  "costReceiptAvailable": export is not None}
        retain(output / "status.json", encode(status))
        if prepared["mode"] == "paid":
            approval = objects.document(args.authorization)["owner"]["document"]
            ledger_raw = assert_digest(args.episode / "ledger.json", prepared["ledger"])
            stream = build_stream(handoff["ledger"], ledger_raw, prepared, policy, source, approval, export)
            retain(output / "intake-stream.json", encode(stream))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    stage = commands.add_parser("prepare")
    stage.add_argument("--registry", type=Path, required=True)
    stage.add_argument("--inputs", required=True)
    stage.add_argument("--sequence", type=int, required=True)
    stage.add_argument("--mode", choices=["paid", "rehearsal"], required=True)
    run = commands.add_parser("capture")
    run.add_argument("--worker", required=True)
    close = commands.add_parser("finish")
    close.add_argument("--output", type=Path, required=True)
    close.add_argument("--completion")
    close.add_argument("--billing")
    for command in (run, close):
        command.add_argument("--prepared", required=True)
        command.add_argument("--authorization", required=True)
        command.add_argument("--signers", type=Path, required=True)
    for command in commands.choices.values():
        command.add_argument("--objects", type=Path, required=True)
        command.add_argument("--episode", type=Path, required=True)
        command.add_argument("--rv", type=Path, required=True)
    args = parser.parse_args()
    os.umask(0o077)
    try:
        require(args.rv.is_absolute(), "reviewed rv path must be absolute")
        objects = Evidence(args.objects)
        args.episode = args.episode.absolute()
        handlers = {"prepare": prepare, "capture": capture, "finish": finish}
        handlers[args.action](args, objects)
    except Invalid as error:
        parser.exit(1, f"episode: {error}\n")
    except (OSError, KeyError, ValueError, TypeError, IndexError, AttributeError, RecursionError, subprocess.TimeoutExpired):
        parser.exit(1, "episode: private evidence is incomplete, malformed or unavailable\n")


if __name__ == "__main__":
    main()
