import { useEffect, useState } from "react";
import type { Family } from "./main";
import { preferences } from "./storage";

const familyKey = "homerunding.family";

export function detailLink(
  page: "device" | "pet",
  id: string,
  family: string,
  care = false,
) {
  const path = page + "/" + encodeURIComponent(id) + (care ? "/care" : "");
  return "#" + path + "?family=" + encodeURIComponent(family);
}

function readRoute() {
  const [path, query] = location.hash.slice(1).split("?");
  const [page, id, section] = path.split("/");
  return {
    page: page || "home",
    id,
    section,
    family: new URLSearchParams(query).get("family"),
  };
}

export function useFamilyRoute(families: Family[]) {
  const [route, setRoute] = useState(readRoute);
  const [preferred, setPreferred] = useState(() => preferences.get(familyKey));
  const selected =
    families.find((item) => item.ID === preferred) ??
    families.find((item) => item.Devices?.length) ??
    families[0];
  const detail = route.page === "device" || route.page === "pet";
  const linked = detail && route.family !== null;
  const family = linked
    ? families.find((item) => item.ID === route.family)
    : selected;

  useEffect(() => {
    function navigate() {
      setRoute(readRoute());
      window.scrollTo(0, 0);
    }
    window.addEventListener("hashchange", navigate);
    return () => window.removeEventListener("hashchange", navigate);
  }, []);

  // Pin old bookmarks to their resolved family before the next navigation.
  useEffect(() => {
    if (detail && !linked && family && route.id) {
      const url =
        location.hash.split("?")[0] +
        "?family=" +
        encodeURIComponent(family.ID);
      history.replaceState(history.state, "", url);
      setRoute(readRoute());
    }
  }, [detail, linked, family, route.id]);

  function selectFamily(id: string) {
    preferences.set(familyKey, id);
    setPreferred(id);
    location.hash = "home";
    setRoute(readRoute());
  }

  return { ...route, family, selectFamily };
}
