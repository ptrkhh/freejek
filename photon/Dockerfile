# Place search for Indonesia: photon (https://github.com/komoot/photon) with OpenStreetMap's places, so riders'
# searches don't hang on the public server. compose.yaml runs it; run.sh says how its data is loaded.
FROM eclipse-temurin:21-jre-noble
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates zstd && rm -rf /var/lib/apt/lists/* \
 && curl -fsSL -o /photon.jar https://github.com/komoot/photon/releases/download/1.3.0/photon-1.3.0.jar \
 && echo "a89707c0045e4807b2a1180e132e68e108d998709f48b6c94b98a6e281f571a5  /photon.jar" | sha256sum -c - \
 && useradd --system --home-dir /data photon && mkdir /data && chown photon /data
COPY --chmod=755 run.sh /run.sh
USER photon
# Indonesia needs about 1 GB; without a cap Java may take a quarter of the machine's memory.
ENV JAVA_TOOL_OPTIONS=-Xmx3g
EXPOSE 2322
ENTRYPOINT ["/run.sh"]
