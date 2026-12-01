import importlib.util
import io
import json
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from http.server import ThreadingHTTPServer
from pathlib import Path

spec=importlib.util.spec_from_file_location("clipcatch_fleet_hub",Path(__file__).with_name("app.py"))
hub=importlib.util.module_from_spec(spec)
spec.loader.exec_module(hub)

class FleetHubTest(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory()
        hub.STATE_FILE=Path(self.temp.name)/"commands.json"
        hub.ADMIN_TOKEN="a"*32
        hub.AGENT_TOKEN="b"*32
        hub.ALLOW_STABLE=False
        hub.LATEST.clear()
        hub.SUBSCRIBERS={"preview":set(),"stable":set()}
        self.server=ThreadingHTTPServer(("127.0.0.1",0),hub.Handler)
        self.server.daemon_threads=True
        threading.Thread(target=self.server.serve_forever,daemon=True).start()
        self.url="http://127.0.0.1:"+str(self.server.server_port)

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.temp.cleanup()

    def send(self,request_id="clipcatch-preview-test15",channel="preview",version="2.0.1-test.15",execute=True):
        body=json.dumps({"request_id":request_id,"channel":channel,
                         "target_version":version,"execute":execute}).encode()
        req=urllib.request.Request(self.url+"/v1/commands",body,
                   {"Authorization":"Bearer "+hub.ADMIN_TOKEN,"Content-Type":"application/json"})
        return urllib.request.urlopen(req,timeout=3)

    def test_rejects_unapproved_stable_or_unknown_versions(self):
        for kw in ({"execute":False},{"channel":"stable","version":"2.0.1"},
                   {"version":"2.0.1-test.15;evil"}):
            with self.assertRaises(urllib.error.HTTPError):
                self.send(**kw)
        self.assertFalse(hub.LATEST)

    def test_durable_latest_command_replays_without_polling(self):
        result=self.send()
        cmd=json.loads(result.read())
        self.assertEqual(cmd["target_version"],"2.0.1-test.15")
        self.assertTrue(hub.STATE_FILE.exists())
        self.assertEqual(json.loads(hub.STATE_FILE.read_text())["preview"]["request_id"],cmd["request_id"])
        req=urllib.request.Request(self.url+"/v1/events?channel=preview",
              headers={"Authorization":"Bearer "+hub.AGENT_TOKEN})
        response=urllib.request.urlopen(req,timeout=4)
        self.assertEqual(response.readline().strip(),b"event: command")
        line=response.readline().decode()
        self.assertTrue(line.startswith("data: "))
        data=json.loads(line.removeprefix("data: "))
        self.assertEqual(data["request_id"],cmd["request_id"])
        response.close()

if __name__=="__main__":
    unittest.main()
