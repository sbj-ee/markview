#!/usr/bin/env python3
"""Test the macOS release signing flow with mocked Apple tools and fake secrets."""
import base64
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parent.parent
SIGN = ROOT / "tools" / "macos_sign_notarize.sh"
SECRETS = [
    "MACOS_CERT_P12_BASE64",
    "MACOS_CERT_PASSWORD",
    "APPLE_TEAM_ID",
    "ASC_KEY_ID",
    "ASC_ISSUER_ID",
    "ASC_KEY_P8_BASE64",
]

MOCK = r'''#!/usr/bin/env python3
import base64, hashlib, json, os, shutil, sys
from pathlib import Path

name = Path(sys.argv[0]).name
args = sys.argv[1:]
base = Path(os.environ["MOCK_BASE"])
state = Path(os.environ["RUNNER_TEMP"]) / "markview-notarize"
fail = os.environ.get("MOCK_FAIL", "")
with open(base / "calls.jsonl", "a") as f:
    f.write(json.dumps([name] + args) + "\n")

def image(p):
    key = hashlib.sha256(str(Path(p).resolve()).encode()).hexdigest()
    return base / "image-data" / key

if name == "file":
    data = Path(args[-1]).read_bytes()
    if data.startswith(b"MACHO-LIB"):
        print("Mach-O 64-bit dynamically linked shared library arm64")
    elif data.startswith(b"MACHO"):
        print("Mach-O 64-bit executable arm64")
    else:
        print("ASCII text")
elif name == "security":
    cmd = args[0]
    if cmd == "list-keychains":
        if "-s" not in args:
            print('    "/example/login.keychain-db"')
    elif cmd == "create-keychain":
        Path(args[-1]).write_text("fake keychain")
    elif cmd == "delete-keychain":
        p = Path(args[-1])
        if not p.exists():
            sys.exit(1)
        p.unlink()
    elif cmd == "find-identity":
        print('  1) AAAA "Developer ID Application: Other (OTHERTEAM1)"')
        print('  2) BBBB "Apple Development: Test (TESTTEAM01)"')
        if fail != "identity":
            print('  3) CCCC "Developer ID Application: Test (TESTTEAM01)"')
elif name == "base64":
    sys.stdout.buffer.write(base64.b64decode(sys.stdin.buffer.read()))
elif name == "codesign":
    if "--verify" in args and fail == "verify":
        sys.exit(1)
elif name == "hdiutil":
    if args[0] == "attach":
        mnt = Path(args[args.index("-mountpoint") + 1])
        shutil.rmtree(mnt)
        shutil.copytree(image(args[-1]), mnt, symlinks=True)
    elif args[0] == "convert":
        src = Path(args[1])
        src = state / "rw-mount" if src == state / "markview-rw.dmg" else image(src)
        dest = Path(args[args.index("-o") + 1])
        shutil.copytree(src, image(dest), symlinks=True)
        dest.write_text("fake disk image")
elif name == "mv":
    src, dest = Path(args[0]), Path(args[1])
    shutil.rmtree(image(dest))
    dest.unlink()
    shutil.move(image(src), image(dest))
    shutil.move(src, dest)
elif name == "ditto":
    if args[0] == "-c":
        Path(args[-1]).write_text("fake zip")
    else:
        shutil.copytree(args[0], args[1], symlinks=True)
elif name == "xcrun":
    if args[:2] == ["notarytool", "submit"]:
        print("  id: test-submission")
        print("  status: Invalid" if fail == "notary" else "  status: Accepted")
    elif args[:2] == ["stapler", "staple"]:
        target = Path(args[2])
        ticket = target / "Contents" / "CodeResources" if target.is_dir() else image(target) / "ticket"
        if fail == "ticket-symlink":
            ticket.symlink_to("Info.plist")
        else:
            ticket.write_text("stapled ticket")
    elif args[:2] == ["stapler", "validate"]:
        if fail == "stapler":
            sys.exit(1)
elif name == "spctl":
    if fail == "spctl":
        sys.exit(1)
'''


class SigningTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.bin = self.base / "bin"
        self.bin.mkdir()
        self.runner = self.base / "runner"
        self.runner.mkdir()
        self.state = self.runner / "markview-notarize"
        mock = self.bin / "mock"
        mock.write_text(MOCK)
        mock.chmod(0o755)
        for name in ["file", "security", "base64", "codesign", "hdiutil", "mv", "ditto", "xcrun", "spctl"]:
            (self.bin / name).symlink_to(mock)
        sleep = self.bin / "sleep"
        sleep.write_text("#!/bin/sh\nexit 0\n")
        sleep.chmod(0o755)

        self.dmg = self.base / "MarkView-1.3.1.dmg"
        self.app = self.dmg / "MarkView.app"
        for rel, data in {
            "Contents/MacOS/markview": b"MACHO main",
            "Contents/Info.plist": b"plist",
            "Contents/PkgInfo": b"APPL????",
            "Contents/entitlements.plist": b"legacy",
            "Contents/_CodeSignature/CodeResources": b"signature",
            "Contents/Resources/markview.icns": b"icon",
        }.items():
            self.put(rel, data)
        (self.dmg / "Applications").symlink_to("/Applications")
        import hashlib
        key = hashlib.sha256(str(self.dmg.resolve()).encode()).hexdigest()
        self.image = self.base / "image-data" / key
        self.image.parent.mkdir()
        self.dmg.rename(self.image)
        self.dmg.write_text("fake disk image")
        self.app = self.image / "MarkView.app"

        self.env = {
            "PATH": str(self.bin) + os.pathsep + os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(self.base),
            "RUNNER_TEMP": str(self.runner),
            "MOCK_BASE": str(self.base),
        }
        for name in SECRETS:
            self.env[name] = "fake-" + name
        self.env["MACOS_CERT_P12_BASE64"] = base64.b64encode(b"fake p12").decode()
        self.env["ASC_KEY_P8_BASE64"] = base64.b64encode(b"fake p8").decode()
        self.env["APPLE_TEAM_ID"] = "TESTTEAM01"

    def put(self, rel, data):
        p = self.app / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_bytes(data)

    def run_sign(self, *args, env=None):
        return subprocess.run(
            ["bash", str(SIGN), *args],
            env=self.env if env is None else env,
            text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
        )

    def calls(self, tool=None):
        p = self.base / "calls.jsonl"
        data = [json.loads(line) for line in p.read_text().splitlines()] if p.exists() else []
        return [c for c in data if tool is None or c[0] == tool]

    def assert_cleaned(self):
        self.assertEqual(self.run_sign("cleanup").returncode, 0)
        self.assertFalse((self.state / "markview-signing.keychain-db").exists())
        for name in ["developer-id.p12", "AuthKey.p8", "keychain-pass", "identity"]:
            self.assertFalse((self.state / name).exists())

    def test_every_missing_secret_fails(self):
        for missing in SECRETS:
            with self.subTest(missing=missing):
                env = dict(self.env)
                del env[missing]
                for command in ["detect", "setup-keychain"]:
                    r = self.run_sign(command, env=env)
                    self.assertNotEqual(r.returncode, 0, r.stdout)
                    self.assertIn("::error::", r.stdout)
                    self.assertIn(missing, r.stdout)
        env = {k: ("" if k in SECRETS else v) for k, v in self.env.items()}
        r = self.run_sign("detect", env=env)
        self.assertNotEqual(r.returncode, 0)
        for name in SECRETS:
            self.assertIn(name, r.stdout)
        self.assertEqual(self.calls("security"), [])
        self.assertFalse(self.state.exists())

    def test_notarization_requires_api_secrets(self):
        for missing in SECRETS[3:]:
            env = dict(self.env)
            del env[missing]
            r = self.run_sign("notarize-dmg", str(self.dmg), env=env)
            self.assertNotEqual(r.returncode, 0)
            self.assertIn("::error::", r.stdout)
            self.assertIn(missing, r.stdout)
        self.assertEqual(self.calls(), [])

    def test_release_signs_notarizes_and_cleans_up(self):
        results = []
        for args in [("detect",), ("setup-keychain",), ("notarize-dmg", str(self.dmg))]:
            r = self.run_sign(*args)
            results.append(r.stdout)
            self.assertEqual(r.returncode, 0, r.stdout)
        self.assert_cleaned()

        self.assertEqual((self.app / "Contents/CodeResources").read_text(), "stapled ticket")
        self.assertTrue((self.app / "Contents/_CodeSignature/CodeResources").is_file())
        self.assertFalse((self.app / "Contents/entitlements.plist").exists())
        self.assertTrue((self.image / "ticket").is_file())
        self.assertEqual(os.readlink(self.image / "Applications"), "/Applications")

        signatures = [c for c in self.calls("codesign") if "--sign" in c]
        self.assertEqual(len(signatures), 2)
        for c in signatures:
            self.assertNotIn("--deep", c)
            self.assertNotIn("--entitlements", c)
            self.assertIn("--timestamp", c)
            self.assertEqual(c[c.index("--sign") + 1], "CCCC")
        self.assertIn("runtime", signatures[0])

        ordered = self.calls()
        notarized = [c for c in ordered if c[:3] == ["xcrun", "notarytool", "submit"]]
        self.assertEqual(len(notarized), 2)
        self.assertTrue(notarized[0][3].endswith(".zip"))
        self.assertEqual(notarized[1][3], str(self.dmg))
        self.assertEqual(len([c for c in ordered if c[:3] == ["xcrun", "stapler", "validate"]]), 3)
        checks = self.calls("spctl")
        self.assertEqual(len(checks), 3)
        self.assertIn("context:primary-signature", checks[1])
        self.assertEqual(
            [c for c in self.calls("security") if c[1:2] == ["list-keychains"]][-1],
            ["security", "list-keychains", "-d", "user", "-s", "/example/login.keychain-db"],
        )
        self.assert_cleaned()
        output = "\n".join(results)
        self.assertIn("::add-mask::", output)
        for name in SECRETS:
            if name != "APPLE_TEAM_ID":
                self.assertNotIn(self.env[name], output)

    def test_signs_nested_code_inside_out(self):
        for rel, data in {
            "Contents/Frameworks/libextra.dylib": b"MACHO-LIB",
            "Contents/PlugIns/plugin.dylib": b"MACHO-LIB",
            "Contents/Frameworks/Test.framework/Versions/A/Test": b"MACHO-LIB",
            "Contents/MacOS/helper": b"MACHO helper",
        }.items():
            self.put(rel, data)
        fw = self.app / "Contents/Frameworks/Test.framework"
        (fw / "Test").symlink_to("Versions/A/Test")
        r = self.run_sign("sign-app", str(self.app), "CCCC")
        self.assertEqual(r.returncode, 0, r.stdout)
        signed = [str(Path(c[-1]).relative_to(self.app)) for c in self.calls("codesign") if "--sign" in c]
        self.assertEqual(signed, [
            "Contents/Frameworks/libextra.dylib",
            "Contents/PlugIns/plugin.dylib",
            "Contents/Frameworks/Test.framework/Versions/A/Test",
            "Contents/Frameworks/Test.framework",
            "Contents/MacOS/helper",
            ".",
        ])
        last = self.calls("codesign")[-1]
        for flag in ["--verify", "--deep", "--strict"]:
            self.assertIn(flag, last)

    def test_wrong_identity_fails(self):
        env = dict(self.env, MOCK_FAIL="identity")
        r = self.run_sign("setup-keychain", env=env)
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("no Developer ID Application identity", r.stdout)
        self.assert_cleaned()

    def test_only_tag_release_uses_apple_secrets(self):
        ci = (ROOT / ".github/workflows/ci.yml").read_text()
        release = (ROOT / ".github/workflows/release.yml").read_text()
        for name in SECRETS:
            self.assertNotIn(name, ci)
            self.assertIn("$" + "{{ secrets." + name + " }}", release)
        self.assertNotRegex(ci, r"\{\{\s*secrets\b")
        self.assertNotRegex(release, r"(?m)^\s+environment:")
        self.assertIn('  push:\n    tags:\n      - "v*"\n', release)
        self.assertNotRegex(release.split("jobs:", 1)[0], r"(?m)^  (pull_request|workflow_dispatch):")

        macos = release.split("  macos:\n", 1)[1].split("\n  release:\n", 1)[0]
        self.assertLess(macos.index("macos_sign_notarize.sh detect"), macos.index("Build .dmg"))
        self.assertLess(macos.index("macos_sign_notarize.sh notarize-dmg"), macos.index("Upload macOS artifacts"))
        self.assertRegex(macos, r"if: always\(\)\n\s+run: tools/macos_sign_notarize.sh cleanup")
        publish = release.split("\n  release:\n", 1)[1]
        self.assertIn("needs: [linux, macos]", publish)


class FailureTests(unittest.TestCase):
    pass


def failure_test(failure):
    def test(self):
        self.assertEqual(self.run_sign("setup-keychain").returncode, 0)
        env = dict(self.env, MOCK_FAIL=failure)
        r = self.run_sign("notarize-dmg", str(self.dmg), env=env)
        self.assertNotEqual(r.returncode, 0, r.stdout)
        self.assertTrue(self.calls("codesign"), r.stdout)
        self.assertFalse((self.image / "ticket").exists())
        self.assert_cleaned()
    return test


for _failure in ["verify", "notary", "stapler", "spctl", "ticket-symlink"]:
    setattr(SigningTests, "test_failure_" + _failure.replace("-", "_"), failure_test(_failure))
del FailureTests


if __name__ == "__main__":
    unittest.main()
