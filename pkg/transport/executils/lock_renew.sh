my_id=$1
file=$2
timeout_cs=$3

read uptime _ < /proc/uptime || exit 10
uptime="${uptime%%.*}${uptime#*.}"
uptime=${uptime#"${uptime%%[!0]*}"}
uptime=${uptime:-0}

lock_version=poly_csi_lock_2

content=$(cat "$file") || exit 11
read -r header l_id l_start l_end _ << EOF
$content
EOF

case "$header" in
"") ;;
"$lock_version")
	: ${l_id:?} ${l_start:?} ${l_end:?}
	if [ ! "$l_id" = "$my_id" ] && [ "$uptime" -gt "$l_start" ] && [ "$uptime" -lt "$l_end" ]; then exit 21; fi
	;;
*) exit 31 ;;
esac

l_end=$((uptime + timeout_cs))
echo "$lock_version $my_id $uptime $l_end" > "$file" || exit 19
