# Road routing for Indonesia: Valhalla (https://github.com/valhalla/valhalla) with OpenStreetMap's roads, so fares
# don't hang on the public server. compose.yaml runs it; run.sh says how its tiles are built.
FROM ghcr.io/valhalla/valhalla-scripted:3.9.3@sha256:d438516425e785442562852d2f38d048478b6895bb15850491b81332f85bc4be
# Real speeds per province and kind of road, as the public server uses; without them trips look about twice as fast.
RUN curl -fsSL -o /default_speeds.json https://raw.githubusercontent.com/OpenStreetMapSpeeds/schema/c9c6872d5ec656f5d290944b44eb1a103ed539fa/default_speeds.json \
 && echo "9953f78c2407b8d2e3701fce6cc93c6a91b207a365a5d2f5564a6d1c231e5ba7  /default_speeds.json" | sha256sum -c - \
 && useradd --system --home-dir /data valhalla && mkdir /data && chown valhalla /data
COPY --chmod=755 run.sh /run.sh
USER valhalla
WORKDIR /data
ENTRYPOINT ["/run.sh"]
CMD ["serve"]
