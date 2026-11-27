import * as dotenv from 'dotenv';
import * as fs from 'fs';
import * as path from 'path';
import type { EnergyData, EnergyMeter } from '../src/types/energy';

dotenv.config();

interface HomeAssistantState {
  entity_id: string;
  state: string;
  attributes: Record<string, any>;
  last_updated: string;
}

// Cost sensors are Home Assistant's energy-dashboard running totals; today's
// cost is how much they grew since midnight. Electricity has one per tariff.
const METERS = [
  {
    label: 'Electricity',
    usage: 'sensor.energy_consumed_today',
    costs: ['sensor.energy_consumed_tariff_1_cost', 'sensor.energy_consumed_tariff_2_cost'],
  },
  {
    label: 'Gas',
    usage: 'sensor.gas_consumed_today',
    costs: ['sensor.slimmelezer_gas_consumed_cost'],
  },
];

const outputPath = path.join(process.cwd(), 'data/energy.json');

function write(data: EnergyData) {
  fs.mkdirSync(path.dirname(outputPath), { recursive: true });
  fs.writeFileSync(outputPath, JSON.stringify(data, null, 2));
}

async function ha<T>(baseUrl: string, token: string, apiPath: string): Promise<T> {
  const response = await fetch(`${baseUrl}/api/${apiPath}`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!response.ok) throw new Error(`${apiPath}: ${response.status}`);
  return response.json() as Promise<T>;
}

/**
 * Growth of each running total since midnight, in the sensor's unit. Like
 * Home Assistant, only a drop of more than 10% counts as a reset to zero;
 * smaller dips (meters glitching after being unavailable) are ignored.
 */
async function growthToday(baseUrl: string, token: string, ids: string[]) {
  const midnight = new Date();
  midnight.setHours(0, 0, 0, 0);
  // minimal_response still includes attributes on each series' first state
  const query = new URLSearchParams({ filter_entity_id: ids.join(','), minimal_response: '' });
  const history = await ha<{ entity_id?: string; state: string; attributes?: Record<string, any> }[][]>(
    baseUrl,
    token,
    `history/period/${midnight.toISOString()}?${query}`,
  );

  const growth = new Map<string, { value: number; unit: string }>();
  for (const series of history) {
    let total = 0;
    let previous: number | null = null;
    for (const { state } of series) {
      const value = Number(state);
      if (state === '' || !Number.isFinite(value)) continue;
      if (previous !== null) {
        if (value >= previous) total += value - previous;
        else if (value < previous * 0.9) total += value;
        else continue;
      }
      previous = value;
    }
    growth.set(series[0].entity_id!, {
      value: total,
      unit: series[0].attributes?.unit_of_measurement ?? '',
    });
  }
  return growth;
}

interface DeviceConsumption {
  stat_consumption: string;
  name?: string;
  included_in_stat?: string;
}

/** The individual devices configured on Home Assistant's energy dashboard. */
function energyDevices(baseUrl: string, token: string): Promise<DeviceConsumption[]> {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(`${baseUrl.replace(/^http/, 'ws')}/api/websocket`);
    ws.onerror = () => reject(new Error('Home Assistant websocket failed'));
    ws.onmessage = event => {
      const message = JSON.parse(String(event.data));
      if (message.type === 'auth_required') {
        ws.send(JSON.stringify({ type: 'auth', access_token: token }));
      } else if (message.type === 'auth_ok') {
        ws.send(JSON.stringify({ id: 1, type: 'energy/get_prefs' }));
      } else if (message.type === 'auth_invalid' || message.success === false) {
        ws.close();
        reject(new Error(`energy/get_prefs: ${JSON.stringify(message)}`));
      } else if (message.id === 1) {
        ws.close();
        resolve(message.result.device_consumption);
      }
    };
  });
}

const KWH_PER_UNIT: Record<string, number> = { Wh: 0.001, kWh: 1, MWh: 1000 };

async function fetchEnergy() {
  try {
    const baseUrl = process.env.HA_BASE_URL;
    const token = process.env.HA_TOKEN;
    if (!baseUrl || !token) {
      throw new Error('Missing Home Assistant credentials in .env file (HA_BASE_URL, HA_TOKEN)');
    }

    // Devices nested in another device are already counted in its total
    const devices = (await energyDevices(baseUrl, token)).filter(d => !d.included_in_stat);
    const growth = await growthToday(baseUrl, token, [
      ...METERS.flatMap(m => m.costs),
      ...devices.map(d => d.stat_consumption),
    ]);

    const meters: EnergyMeter[] = [];
    for (const meter of METERS) {
      const state = await ha<HomeAssistantState>(baseUrl, token, `states/${meter.usage}`);
      const meterCosts = meter.costs.map(id => growth.get(id)?.value ?? NaN);
      const cost = meterCosts.reduce((sum, c) => sum + c, 0);
      meters.push({
        label: meter.label,
        usage: Number(state.state),
        unit: state.attributes.unit_of_measurement || '',
        cost: Number.isNaN(cost) ? null : cost,
        lastUpdated: state.last_updated,
      });
      console.log(`✓ ${meter.label}: ${state.state} ${state.attributes.unit_of_measurement}`);
    }

    const consumers = devices
      .map(device => {
        const g = growth.get(device.stat_consumption);
        return {
          name: device.name ?? device.stat_consumption,
          usage: g ? g.value * (KWH_PER_UNIT[g.unit] ?? NaN) : 0,
        };
      })
      .filter(c => Number.isFinite(c.usage));

    write({ fetchedAt: new Date().toISOString(), meters, consumers });
    console.log(`Data saved to ${outputPath}`);
  } catch (error) {
    console.error('Error fetching energy data:', (error as Error).message);
    write({ fetchedAt: new Date().toISOString(), meters: [], consumers: [], error: (error as Error).message });
    process.exit(1);
  }
}

fetchEnergy();
