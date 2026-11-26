export interface EnergyMeter {
  label: string;
  /** Consumed today. */
  usage: number;
  unit: string;
  /** Cost of today's usage, in euros. */
  cost: number | null;
  lastUpdated: string;
}

/** A device on Home Assistant's energy dashboard. */
export interface EnergyConsumer {
  name: string;
  /** Electricity consumed today, in kWh. */
  usage: number;
}

export interface EnergyData {
  fetchedAt: string;
  meters: EnergyMeter[];
  consumers: EnergyConsumer[];
  error?: string;
}
