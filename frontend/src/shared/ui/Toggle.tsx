import type React from "react";
import { Switch } from "./switch";

export interface ToggleProps {
	label: string;
	checked: boolean;
	onChange: (checked: boolean) => void;
	disabled?: boolean;
	className?: string;
}

export const Toggle: React.FC<ToggleProps> = ({
	label,
	checked,
	onChange,
	disabled = false,
	className,
}) => {
	return (
		<Switch
			aria-label={label}
			checked={checked}
			onCheckedChange={onChange}
			disabled={disabled}
			className={className}
		/>
	);
};
