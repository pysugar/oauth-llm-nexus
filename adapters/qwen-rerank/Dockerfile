FROM ghcr.io/astral-sh/uv:0.9.28@sha256:59240a65d6b57e6c507429b45f01b8f2c7c0bbeee0fb697c41a39c6a8e3a4cfb AS uv
FROM python:3.12-slim@sha256:ccc7089399c8bb65dd1fb3ed6d55efa538a3f5e7fca3f5988ac3b5b87e593bf0
ADD --checksum=sha256:72b7a1a33c48f3195efeb044111b34ae684b1e640bb6495c832443b798601cd5 https://deb.debian.org/debian/pool/main/g/gcc-14/libgomp1_14.2.0-19_amd64.deb /tmp/libgomp.deb
RUN dpkg -i /tmp/libgomp.deb && rm /tmp/libgomp.deb
COPY --from=uv /uv /usr/local/bin/uv
RUN uv pip install --system --no-cache \
    'llama-cpp-python @ https://github.com/abetlen/llama-cpp-python/releases/download/v0.3.36/llama_cpp_python-0.3.36-py3-none-manylinux2014_x86_64.manylinux_2_17_x86_64.whl#sha256=c8a3e98093e950d7a770f794842e36f2db82b2933e8762ed7b5ffd435011e8e4' \
    numpy==2.5.5 diskcache==5.6.3 jinja2==3.1.6 markupsafe==3.0.4 typing-extensions==4.16.0
WORKDIR /app
RUN python -c "from llama_cpp import Llama, llama_get_logits_ith"
COPY --chmod=0444 server.py check.py ./
USER 65534:65534
ENV PYTHONDONTWRITEBYTECODE=1
EXPOSE 8187
CMD ["python", "server.py"]
