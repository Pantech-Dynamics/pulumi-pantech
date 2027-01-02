"""Runs the example with Pulumi mocks: no cloud calls, no credentials.

    python -m pip install -r requirements.txt
    python -m unittest test_main.py
"""

import asyncio
import importlib.util
import unittest
from pathlib import Path

import pulumi

CREATED = []


class Mocks(pulumi.runtime.Mocks):
    def new_resource(self, args):
        CREATED.append(args.typ)
        return [args.name + "_id", {**args.inputs, "publicIpv4": "203.0.113.10"}]

    def call(self, args):
        return {}


# Newer Python versions no longer create an event loop on demand.
asyncio.set_event_loop(asyncio.new_event_loop())
pulumi.runtime.set_mocks(Mocks(), project="pantech-example-py", stack="dev", preview=False)
pulumi.runtime.set_all_config(
    {
        "pantech-example-py:sshPublicKey": "ssh-ed25519 AAAA test",
        "pantech-example-py:valkeyPassword": "a-long-test-password",
    },
    ["pantech-example-py:valkeyPassword"],
)

_spec = importlib.util.spec_from_file_location("example_program", Path(__file__).parent / "__main__.py")
program = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(program)


class ExampleTest(unittest.TestCase):
    @pulumi.runtime.test
    def test_program_declares_every_resource(self):
        def check(args):
            user_data = args[0]
            self.assertTrue(user_data.startswith("#cloud-config"))
            self.assertEqual(len(CREATED), 13, CREATED)

        # Wait for the resources declared last, so every resource is registered.
        return pulumi.Output.all(
            program.web.user_data,
            program.shop.urn,
            program.cache.urn,
            program.golden.urn,
            program.from_image.urn,
            program.server_burst.urn,
        ).apply(check)


if __name__ == "__main__":
    unittest.main()
