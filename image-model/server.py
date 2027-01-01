# The image model of M3-06. Only our API calls it:
#   POST /check with a JPEG answers {"nsfw": 0.02}, from 0 (normal) to 1 (explicit)
#   GET /health answers ok
# It never saves a picture and never logs the number.
import io
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock

import torch
from PIL import Image
from transformers import ViTForImageClassification, ViTImageProcessorPil

processor = ViTImageProcessorPil.from_pretrained("/model")
model = ViTForImageClassification.from_pretrained("/model", use_safetensors=True)
NSFW = model.config.label2id["nsfw"]
one_at_a_time = Lock()  # many pictures at the same moment would need too much memory


def check(jpeg):
    picture = Image.open(io.BytesIO(jpeg), formats=["JPEG"]).convert("RGB")
    with torch.inference_mode():  # we only use the model and don't train it
        scores = model(**processor(picture, return_tensors="pt")).logits[0]
    return scores.softmax(0)[int(NSFW)].item()


class Handler(BaseHTTPRequestHandler):
    timeout = 10  # seconds to wait for a caller that stops sending

    def do_GET(self):
        if self.path == "/health":
            self.answer(200, "ok")
        else:
            self.answer(404, "not found")

    def do_POST(self):
        if self.path != "/check":
            return self.answer(404, "not found")
        jpeg = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        try:
            with one_at_a_time:
                number = check(jpeg)
        except OSError:  # Pillow can't read it
            return self.answer(400, "not a JPEG")
        self.answer(200, json.dumps({"nsfw": number}))

    def answer(self, status, text):
        self.send_response(status)
        self.end_headers()
        self.wfile.write(text.encode())


print("image model ready", flush=True)
ThreadingHTTPServer(("", 8000), Handler).serve_forever()
