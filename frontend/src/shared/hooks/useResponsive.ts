import { useEffect, useState } from "react";

export type Breakpoint = "sm" | "md" | "lg" | "xl";

const breakpoints: Record<Breakpoint, number> = {
	sm: 640,
	md: 768,
	lg: 900,
	xl: 1200,
};

function getBreakpoint(width: number): Breakpoint {
	if (width < breakpoints.md) return "sm";
	if (width < breakpoints.lg) return "md";
	if (width < breakpoints.xl) return "lg";
	return "xl";
}

export function useResponsive() {
	const [breakpoint, setBreakpoint] = useState<Breakpoint>(() => getBreakpoint(window.innerWidth));

	useEffect(() => {
		let rafId: number;
		const handleResize = () => {
			cancelAnimationFrame(rafId);
			rafId = requestAnimationFrame(() => {
				setBreakpoint(getBreakpoint(window.innerWidth));
			});
		};
		window.addEventListener("resize", handleResize);
		return () => {
			cancelAnimationFrame(rafId);
			window.removeEventListener("resize", handleResize);
		};
	}, []);

	return {
		breakpoint,
		isSm: breakpoint === "sm",
		isMd: breakpoint === "md",
		isLg: breakpoint === "lg",
		isXl: breakpoint === "xl",
		isBelowLg: breakpoint === "sm" || breakpoint === "md",
		isBelowMd: breakpoint === "sm",
	};
}
