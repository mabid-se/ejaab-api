# The recipe for packaging the image model into a container (M3-06).
FROM python:3.13-slim

# torch is the version for normal processors. The one for graphics cards is several GB bigger.
RUN pip install --no-cache-dir torch==2.16.0 --index-url https://download.pytorch.org/whl/cpu
RUN pip install --no-cache-dir transformers==5.27.1 pillow==13.0.0

# Falconsai/nsfw_image_detection (Apache-2.0) at one fixed version, downloaded now and not while
# running. The build stops if a file is not exactly the one we chose. Only .safetensors holds the
# model, because the other formats can run hidden code.
WORKDIR /model
ADD --chmod=644 --checksum=sha256:97b2ce64ec146884b37f98ee7944ca4891aa72f6827dc0cb10684a1cbecd5830 https://huggingface.co/Falconsai/nsfw_image_detection/resolve/96cb0d0342c7afb80cab76ecc58b265fa44da256/model.safetensors ./
ADD --chmod=644 --checksum=sha256:cd8c0a19566f199b5c64da402f1d6a9daf80d094fe6536befb060a2cc59449c2 https://huggingface.co/Falconsai/nsfw_image_detection/resolve/96cb0d0342c7afb80cab76ecc58b265fa44da256/config.json ./
ADD --chmod=644 --checksum=sha256:a34861a24e781942424ad790b82bc99348404a2e64ea882de88c40905851698d https://huggingface.co/Falconsai/nsfw_image_detection/resolve/96cb0d0342c7afb80cab76ecc58b265fa44da256/preprocessor_config.json ./

# Never look for anything on the internet.
ENV HF_HUB_OFFLINE=1

COPY server.py /server.py
# Run as a normal user, not as root (the all-powerful user).
USER nobody
CMD ["python", "-u", "/server.py"]
