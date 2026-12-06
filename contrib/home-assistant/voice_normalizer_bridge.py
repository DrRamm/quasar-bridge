"""Expose the strict light parser to Quasar Bridge through Home Assistant MCP."""

import voluptuous as vol
from homeassistant.components.homeassistant.exposed_entities import async_should_expose
from homeassistant.core import HomeAssistant, ServiceCall, SupportsResponse

from .const import DOMAIN
from .conversation import async_apply_result
from .strict import resolve


def register_bridge_service(hass: HomeAssistant) -> None:
    async def bridge_light(call: ServiceCall) -> dict:
        result = resolve(call.data["text"])
        if not result or result.get("scene") or result.get("confidence") != 1.0:
            return {"handled": False}

        entities = result["entities"]
        if not entities or any(
            (state := hass.states.get(entity)) is None
            or state.state not in ("on", "off")
            or not async_should_expose(hass, "conversation", entity)
            for entity in entities
        ):
            return {"handled": True, "speech": "Запрошенный свет недоступен."}

        if await async_apply_result(hass, result, call.context) is None:
            return {"handled": True, "speech": "Запрошенный свет недоступен."}

        confirmed = all(
            (state := hass.states.get(entity)) is not None and state.state == result["action"]
            for entity in entities
        )
        return {"handled": True, "executed": True, "speech": "Готово." if confirmed else ""}

    hass.services.async_register(
        DOMAIN,
        "bridge_light",
        bridge_light,
        schema=vol.Schema({vol.Required("text"): vol.All(str, vol.Length(min=1, max=512))}),
        supports_response=SupportsResponse.ONLY,
    )
