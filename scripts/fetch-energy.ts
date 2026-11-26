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

/** Growth of each running total since midnight. A drop counts as a reset to zero. */
async function costsToday(baseUrl: string, token: string, ids: string[]) {
  const midnight = new Date();
  midnight.setHours(0, 0, 0, 0);
  const query = new URLSearchParams({
    filter_entity_id: ids.join(','),
    minimal_response: '',
    no_attributes: '',
  });
  const history = await ha<{ entity_id?: string; state: string }[][]>(
    baseUrl,
    token,
    `history/period/${midnight.toISOString()}?${query}`,
  );

  const costs = new Map<string, number>();
  for (const series of history) {
    let total = 0;
    let previous: number | null = null;
    for (const { state } of series) {
      const value = Number(state);
      if (state === '' || !Number.isFinite(value)) continue;
      if (previous !== null) total += value >= previous ? value - previous : value;
      previous = value;
    }
    costs.set(series[0].entity_id!, total);
  }
  return costs;
}

async function fetchEnergy() {
  try {
    const baseUrl = process.env.HA_BASE_URL;
    const token = process.env.HA_TOKEN;
    if (!baseUrl || !token) {
      throw new Error('Missing Home Assistant credentials in .env file (HA_BASE_URL, HA_TOKEN)');
    }

    const costs = await costsToday(baseUrl, token, METERS.flatMap(m => m.costs));

    const meters: EnergyMeter[] = [];
    for (const meter of METERS) {
      const state = await ha<HomeAssistantState>(baseUrl, token, `states/${meter.usage}`);
      const meterCosts = meter.costs.map(id => costs.get(id) ?? NaN);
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

    write({ fetchedAt: new Date().toISOString(), meters });
    console.log(`Data saved to ${outputPath}`);
  } catch (error) {
    console.error('Error fetching energy data:', (error as Error).message);
    write({ fetchedAt: new Date().toISOString(), meters: [], error: (error as Error).message });
    process.exit(1);
  }
}

fetchEnergy();
